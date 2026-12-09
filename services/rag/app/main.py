"""FastAPI entry point for the RAG service."""

import logging
from contextlib import asynccontextmanager

from fastapi import FastAPI
from minio import Minio
from qdrant_client import QdrantClient

from app.config import settings
from app.embeddings import SentenceTransformerEmbedder
from app.grpc_server import build_server
from app.indexing import IndexingService
from app.llm import OllamaProvider
from app.object_store import MinioReader
from app.query import QueryService
from app.vectorstore import VectorStore

logging.basicConfig(level=settings.log_level.upper())


@asynccontextmanager
async def lifespan(_: FastAPI):
    embedder = SentenceTransformerEmbedder(settings.embedding_model)
    store = VectorStore(
        QdrantClient(url=settings.qdrant_url), settings.qdrant_collection, embedder.dimension
    )
    minio = Minio(
        settings.minio_endpoint,
        access_key=settings.minio_root_user,
        secret_key=settings.minio_root_password,
        secure=settings.minio_use_ssl,
    )
    indexing = IndexingService(
        MinioReader(minio, settings.minio_bucket),
        embedder,
        store,
        chunk_size=settings.chunk_size,
        chunk_overlap=settings.chunk_overlap,
        max_bytes=settings.max_document_bytes,
    )
    llm = OllamaProvider(settings.ollama_url, settings.ollama_model)
    query = QueryService(embedder, store, llm)
    server = build_server(indexing, query, settings.grpc_port)
    server.start()
    try:
        yield
    finally:
        server.stop(grace=5)


app = FastAPI(title="docmind-grid RAG service", lifespan=lifespan)


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "rag"}
