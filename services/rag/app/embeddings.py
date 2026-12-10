"""Embedding models."""

from typing import Protocol


class Embedder(Protocol):
    dimension: int

    def embed(self, texts: list[str]) -> list[list[float]]:
        """Embed document passages."""
        ...

    def embed_query(self, text: str) -> list[float]:
        """Embed a search question."""
        ...


class SentenceTransformerEmbedder:
    """Local sentence-transformers model, loaded lazily on first use."""

    def __init__(self, model_name: str, dimension: int = 384) -> None:
        self._model_name = model_name
        self._model = None
        self.dimension = dimension
        # E5 models are trained with these prefixes; retrieval quality drops without them.
        is_e5 = "e5" in model_name.lower()
        self._query_prefix = "query: " if is_e5 else ""
        self._passage_prefix = "passage: " if is_e5 else ""

    def embed(self, texts: list[str]) -> list[list[float]]:
        return self._encode([self._passage_prefix + t for t in texts])

    def embed_query(self, text: str) -> list[float]:
        return self._encode([self._query_prefix + text])[0]

    def _encode(self, texts: list[str]) -> list[list[float]]:
        if self._model is None:
            from sentence_transformers import SentenceTransformer

            self._model = SentenceTransformer(self._model_name)
        vectors = self._model.encode(texts, normalize_embeddings=True, batch_size=32)
        return vectors.tolist()
