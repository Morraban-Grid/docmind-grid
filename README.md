# docmind-grid

Private document intelligence system based on Retrieval-Augmented Generation (RAG).

> Work in progress. This repository was restarted from scratch.

## Planned stack

- Go (Gin, GORM, slog) - core orchestration and REST API
- Python (FastAPI) - AI pipeline
- gRPC - inter-service communication
- PostgreSQL, Qdrant, MinIO
- Ollama (default) with an optional Claude Code provider
- React, Vite, TypeScript, Tailwind CSS - frontend
- Docker, GitHub Actions, Gitleaks, CodeQL, Trivy

## Privacy note

The optional `claude-code` provider sends document fragments to Anthropic.
Use only non-sensitive test documents with it. Ollama keeps everything local.

## License

MIT
