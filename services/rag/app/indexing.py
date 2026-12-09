"""Document indexing pipeline: read -> extract -> chunk -> embed -> store."""

import logging

from app.chunking import chunk_pages
from app.embeddings import Embedder
from app.extraction import extract_pages
from app.object_store import ObjectReader
from app.vectorstore import VectorStore

log = logging.getLogger(__name__)


class EmptyDocument(ValueError):
    """Raised when no text could be extracted (for example a scanned PDF without OCR)."""


class IndexingService:
    def __init__(
        self,
        reader: ObjectReader,
        embedder: Embedder,
        store: VectorStore,
        *,
        chunk_size: int,
        chunk_overlap: int,
        max_bytes: int,
    ) -> None:
        self._reader = reader
        self._embedder = embedder
        self._store = store
        self._chunk_size = chunk_size
        self._chunk_overlap = chunk_overlap
        self._max_bytes = max_bytes

    def index_document(
        self, user_id: str, document_id: str, object_key: str, content_type: str
    ) -> int:
        data = self._reader.read(object_key, self._max_bytes)
        pages = extract_pages(data, content_type)
        chunks = chunk_pages(pages, self._chunk_size, self._chunk_overlap)
        if not chunks:
            raise EmptyDocument("no extractable text in document")
        vectors = self._embedder.embed([c.text for c in chunks])
        # Replace any previous version of this document.
        self._store.delete_document(user_id, document_id)
        self._store.upsert(user_id, document_id, chunks, vectors)
        log.info("indexed document", extra={"document_id": document_id, "chunks": len(chunks)})
        return len(chunks)

    def delete_document(self, user_id: str, document_id: str) -> None:
        """Remove all chunks of a document. Safe to call for unknown documents."""
        self._store.delete_document(user_id, document_id)
