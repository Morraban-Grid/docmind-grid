"""Qdrant access. Every read and delete is scoped to a user."""

import uuid
from dataclasses import dataclass

from qdrant_client import QdrantClient, models

from app.chunking import Chunk

_NAMESPACE = uuid.UUID("6f1c2f4e-3b0a-4c55-9a53-0a1d7f6b8d10")


@dataclass(frozen=True)
class SearchHit:
    document_id: str
    page: int
    text: str
    score: float


class VectorStore:
    def __init__(self, client: QdrantClient, collection: str, dimension: int) -> None:
        self._client = client
        self._collection = collection
        if not client.collection_exists(collection):
            client.create_collection(
                collection,
                vectors_config=models.VectorParams(size=dimension, distance=models.Distance.COSINE),
            )
            for field in ("user_id", "document_id"):
                client.create_payload_index(collection, field, models.PayloadSchemaType.KEYWORD)

    def upsert(
        self, user_id: str, document_id: str, chunks: list[Chunk], vectors: list[list[float]]
    ) -> None:
        # Deterministic ids make re-indexing a document idempotent.
        points = [
            models.PointStruct(
                id=str(uuid.uuid5(_NAMESPACE, f"{document_id}:{c.index}")),
                vector=v,
                payload={
                    "user_id": user_id,
                    "document_id": document_id,
                    "page": c.page,
                    "chunk_index": c.index,
                    "text": c.text,
                },
            )
            for c, v in zip(chunks, vectors, strict=True)
        ]
        self._client.upsert(self._collection, points=points, wait=True)

    def delete_document(self, user_id: str, document_id: str) -> None:
        # Also clean collections left by earlier embedding models, so deleted text never lingers.
        names = {c.name for c in self._client.get_collections().collections}
        legacy = {n for n in names if n == "chunks" or n.startswith("chunks_")}
        selector = models.FilterSelector(filter=self._filter(user_id, document_id))
        for name in legacy | {self._collection}:
            self._client.delete(name, points_selector=selector, wait=True)

    def search(self, user_id: str, vector: list[float], top_k: int) -> list[SearchHit]:
        result = self._client.query_points(
            self._collection,
            query=vector,
            query_filter=self._filter(user_id),
            limit=top_k,
            with_payload=True,
        )
        return [
            SearchHit(
                document_id=p.payload["document_id"],
                page=p.payload["page"],
                text=p.payload["text"],
                score=p.score,
            )
            for p in result.points
        ]

    @staticmethod
    def _filter(user_id: str, document_id: str | None = None) -> models.Filter:
        must = [models.FieldCondition(key="user_id", match=models.MatchValue(value=user_id))]
        if document_id:
            must.append(
                models.FieldCondition(key="document_id", match=models.MatchValue(value=document_id))
            )
        return models.Filter(must=must)
