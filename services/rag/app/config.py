"""Service configuration loaded from environment variables."""

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    llm_provider: str = "ollama"  # "ollama" (default) or "claude-code"
    ollama_url: str = "http://ollama:11434"
    ollama_model: str = "llama3.2:3b"
    log_level: str = "info"

    qdrant_url: str = "http://qdrant:6333"
    qdrant_collection: str = "chunks"

    minio_endpoint: str = "minio:9000"
    minio_root_user: str = ""
    minio_root_password: str = ""
    minio_bucket: str = "documents"
    minio_use_ssl: bool = False

    embedding_model: str = "sentence-transformers/all-MiniLM-L6-v2"
    chunk_size: int = 800
    chunk_overlap: int = 100
    max_document_bytes: int = 25 * 1024 * 1024

    grpc_port: int = 50051


settings = Settings()
