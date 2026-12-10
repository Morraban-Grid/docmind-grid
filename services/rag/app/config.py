"""Service configuration loaded from environment variables."""

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    llm_provider: str = "ollama"  # "ollama" (default) or "claude-code"
    ollama_url: str = "http://ollama:11434"
    ollama_model: str = "llama3.2:3b"
    claude_code_path: str = "claude"
    claude_code_model: str = "sonnet"
    claude_code_timeout: float = 180.0
    claude_code_privacy_ack: bool = False
    log_level: str = "info"

    qdrant_url: str = "http://qdrant:6333"
    # One collection per embedding model: vectors from different models are not comparable.
    qdrant_collection: str = "chunks_e5_small"

    minio_endpoint: str = "minio:9000"
    minio_root_user: str = ""
    minio_root_password: str = ""
    minio_bucket: str = "documents"
    minio_use_ssl: bool = False

    embedding_model: str = "intfloat/multilingual-e5-small"
    chunk_size: int = 800
    chunk_overlap: int = 100
    max_document_bytes: int = 25 * 1024 * 1024

    grpc_port: int = 50051
    # Shared secret the Go API must send with every gRPC call.
    internal_token: str = ""


settings = Settings()
