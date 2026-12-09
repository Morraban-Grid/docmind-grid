"""FastAPI entry point for the RAG service."""

from fastapi import FastAPI

app = FastAPI(title="docmind-grid RAG service")


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "rag"}
