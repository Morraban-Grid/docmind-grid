import grpc
import pytest
from qdrant_client import QdrantClient

from app.chunking import Chunk, chunk_pages
from app.extraction import DOCX, PDF, Page, UnsupportedContentType, extract_pages
from app.gen import rag_pb2
from app.grpc_server import RagServicer
from app.indexing import EmptyDocument, IndexingService
from app.vectorstore import VectorStore
from tests.helpers import FakeEmbedder, FakeReader, make_docx, make_pdf


def test_extract_pdf_pages() -> None:
    pages = extract_pages(make_pdf(["First page about cats", "Second page about dogs"]), PDF)
    assert [p.number for p in pages] == [1, 2]
    assert "cats" in pages[0].text and "dogs" in pages[1].text


def test_extract_docx() -> None:
    pages = extract_pages(make_docx(["Hello world", "", "Second paragraph"]), DOCX)
    assert len(pages) == 1
    assert "Hello world" in pages[0].text and "Second paragraph" in pages[0].text


def test_extract_rejects_unknown_type() -> None:
    with pytest.raises(UnsupportedContentType):
        extract_pages(b"x", "text/plain")


def test_chunking_respects_size_and_keeps_pages() -> None:
    pages = [Page(1, "word " * 400), Page(2, "short page")]
    chunks = chunk_pages(pages, chunk_size=200, chunk_overlap=20)
    assert all(len(c.text) <= 200 for c in chunks)
    assert [c.index for c in chunks] == list(range(len(chunks)))
    assert chunks[-1].page == 2 and len(chunks) > 2


def build(objects: dict[str, bytes]) -> tuple[IndexingService, VectorStore, FakeEmbedder]:
    embedder = FakeEmbedder()
    store = VectorStore(QdrantClient(":memory:"), "test", embedder.dimension)
    svc = IndexingService(
        FakeReader(objects), embedder, store, chunk_size=300, chunk_overlap=30, max_bytes=1_000_000
    )
    return svc, store, embedder


def test_index_and_search_is_scoped_per_user() -> None:
    objects = {
        "alice/doc1": make_pdf(["Quarterly revenue grew by twelve percent in Europe"]),
        "bob/doc2": make_pdf(["Quarterly revenue fell in Asia"]),
    }
    svc, store, emb = build(objects)
    assert svc.index_document("alice", "doc1", "alice/doc1", PDF) >= 1
    svc.index_document("bob", "doc2", "bob/doc2", PDF)

    query = emb.embed(["revenue in Europe"])[0]
    hits = store.search("alice", query, top_k=5)
    assert hits and all(h.document_id == "doc1" for h in hits)
    assert hits[0].page == 1 and "Europe" in hits[0].text
    assert all(h.document_id == "doc2" for h in store.search("bob", query, top_k=5))
    assert store.search("mallory", query, top_k=5) == []


def test_reindexing_is_idempotent_and_delete_works() -> None:
    svc, store, emb = build({"k": make_docx(["Alpha beta gamma delta"])})
    svc.index_document("u", "d", "k", DOCX)
    svc.index_document("u", "d", "k", DOCX)
    query = emb.embed(["alpha"])[0]
    assert len(store.search("u", query, top_k=10)) == 1
    store.delete_document("u", "d")
    assert store.search("u", query, top_k=10) == []


def test_empty_document_is_rejected() -> None:
    svc, _, _ = build({"k": make_pdf([""])})
    with pytest.raises(EmptyDocument):
        svc.index_document("u", "d", "k", PDF)


class Ctx:
    def abort(self, code, msg):
        raise RuntimeError(f"{code.name}:{msg}")


def test_grpc_servicer_maps_errors() -> None:
    svc, _, _ = build({"ok": make_docx(["some text here"]), "empty": make_pdf([""])})
    servicer = RagServicer(svc, None)

    def req(key: str, ct: str = DOCX) -> rag_pb2.IndexDocumentRequest:
        return rag_pb2.IndexDocumentRequest(
            document_id="d", user_id="u", object_key=key, content_type=ct
        )

    assert servicer.IndexDocument(req("ok"), Ctx()).chunks_indexed >= 1
    with pytest.raises(RuntimeError, match=grpc.StatusCode.FAILED_PRECONDITION.name):
        servicer.IndexDocument(req("empty", PDF), Ctx())
    with pytest.raises(RuntimeError, match=grpc.StatusCode.INVALID_ARGUMENT.name):
        servicer.IndexDocument(req("ok", "text/plain"), Ctx())
    with pytest.raises(RuntimeError, match=grpc.StatusCode.INVALID_ARGUMENT.name):
        servicer.IndexDocument(rag_pb2.IndexDocumentRequest(), Ctx())
    with pytest.raises(RuntimeError, match=grpc.StatusCode.INTERNAL.name):
        servicer.IndexDocument(req("missing"), Ctx())


def test_grpc_delete_document_is_idempotent_and_scoped() -> None:
    svc, store, emb = build({"k": make_docx(["Alpha beta gamma"])})
    servicer = RagServicer(svc, None)
    svc.index_document("u", "d", "k", DOCX)
    query = emb.embed(["alpha"])[0]

    # Another user's delete request must not touch this user's chunks.
    servicer.DeleteDocument(rag_pb2.DeleteDocumentRequest(document_id="d", user_id="x"), Ctx())
    assert len(store.search("u", query, top_k=5)) == 1

    for _ in range(2):  # second call proves idempotency
        servicer.DeleteDocument(rag_pb2.DeleteDocumentRequest(document_id="d", user_id="u"), Ctx())
    assert store.search("u", query, top_k=5) == []
    with pytest.raises(RuntimeError, match=grpc.StatusCode.INVALID_ARGUMENT.name):
        servicer.DeleteDocument(rag_pb2.DeleteDocumentRequest(), Ctx())


def test_delete_also_cleans_collections_from_older_embedding_models() -> None:
    emb = FakeEmbedder()
    client = QdrantClient(":memory:")
    old = VectorStore(client, "chunks", emb.dimension)
    new = VectorStore(client, "chunks_new", emb.dimension)
    chunk = [Chunk(0, 1, "secret text")]
    for store in (old, new):
        store.upsert("u", "d", chunk, emb.embed(["secret text"]))
        store.upsert("u", "keep", chunk, emb.embed(["secret text"]))

    new.delete_document("u", "d")

    query = emb.embed_query("secret text")
    for store in (old, new):
        assert [h.document_id for h in store.search("u", query, top_k=5)] == ["keep"]
