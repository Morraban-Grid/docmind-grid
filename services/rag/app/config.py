"""Service configuration loaded from environment variables."""

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    llm_provider: str = "ollama"  # "ollama" (default) or "claude-code"
    ollama_url: str = "http://ollama:11434"
    ollama_model: str = "llama3.2:3b"
    log_level: str = "info"


settings = Settings()
