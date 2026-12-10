import numpy as np

from app.embeddings import SentenceTransformerEmbedder


class FakeModel:
    def __init__(self) -> None:
        self.seen: list[str] = []

    def encode(self, texts, **_):
        self.seen += texts
        return np.zeros((len(texts), 384))


def build(name: str) -> tuple[SentenceTransformerEmbedder, FakeModel]:
    embedder, model = SentenceTransformerEmbedder(name), FakeModel()
    embedder._model = model
    return embedder, model


def test_e5_models_get_query_and_passage_prefixes() -> None:
    embedder, model = build("intfloat/multilingual-e5-small")
    embedder.embed(["doc"])
    embedder.embed_query("question")
    assert model.seen == ["passage: doc", "query: question"]


def test_other_models_get_no_prefix() -> None:
    embedder, model = build("sentence-transformers/all-MiniLM-L6-v2")
    embedder.embed(["doc"])
    embedder.embed_query("question")
    assert model.seen == ["doc", "question"]
