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

## API (authentication)

| Method | Path | Description |
| --- | --- | --- |
| POST | `/api/auth/register` | Create an account (`email`, `password` 8-72 bytes) |
| POST | `/api/auth/login` | Returns a 1-hour JWT access token |
| GET | `/api/me` | Current user (requires `Authorization: Bearer <token>`) |
| GET | `/api/health` | Liveness check |
| POST | `/api/documents` | Upload a PDF or DOCX (multipart field `file`, max `MAX_UPLOAD_MB`) |
| GET | `/api/documents` | List your documents |
| GET | `/api/documents/{id}` | Get one of your documents |
| DELETE | `/api/documents/{id}` | Delete a document, its stored file and its indexed chunks |
| POST | `/api/documents/{id}/reindex` | Retry indexing (only when not already processing) |

Passwords are hashed with bcrypt (cost 12). `JWT_SECRET` must be at least 32 bytes.

Uploads are validated by file signature (not only extension) and stored in MinIO under
server-generated keys. Users can only see and delete their own documents.

## RAG service (indexing)

The Python service exposes a gRPC `IndexDocument` call (see `proto/rag.proto`). It reads the file
from MinIO, extracts text (PDF via `pypdf`, DOCX via `python-docx`), splits it into overlapping
chunks (LangChain text splitters), embeds them locally with `sentence-transformers`
(`all-MiniLM-L6-v2`) and stores them in Qdrant. Every vector carries the owner's `user_id`, and all
searches are filtered by it. Scanned PDFs without a text layer are rejected (no OCR yet).

The gRPC port is not published to the host; only the API container reaches it.
Regenerate the Python stubs with `scripts/gen-proto-python.sh`.

## Document lifecycle

Uploading returns immediately with `status: "processing"`. The API indexes the document in the
background through gRPC and the status becomes `ready` or `failed` (with a short `status_note`).
Deleting a document removes its vectors first; if the RAG service is unreachable the delete
fails with 502 so that deleted content can never remain searchable.

## Asking questions

`POST /api/query` with `{"question": "...", "top_k": 4}` streams the answer as Server-Sent Events:

| Event | Payload |
| --- | --- |
| `sources` | `[{document_id, filename, page, snippet}]`, sent first |
| `token` | `{"text": "..."}`, repeated |
| `done` | `{}` |
| `error` | `{"error": "..."}` if the stream breaks after it started |

The service retrieves the most relevant chunks from the caller's documents only, asks the model to
answer using just those excerpts and to cite them as `[1]`, `[2]`... When nothing relevant is found
it answers that without calling the model. Excerpts are treated as untrusted data in the prompt.

Pull the default model once before the first query:

```sh
docker compose -f deployments/docker-compose.yml exec ollama ollama pull llama3.2:3b
```
