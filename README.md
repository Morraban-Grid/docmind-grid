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
(`intfloat/multilingual-e5-small`, so documents and questions may be in different languages) and stores them in Qdrant. Every vector carries the owner's `user_id`, and all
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

## Claude Code provider (optional)

Ollama is the default and keeps everything on your machine. As an optional alternative the RAG
service can answer by calling the local `claude -p` CLI, which uses your existing Claude
subscription (no extra API cost; it consumes your plan's usage). It is meant for **personal, local
use only** - do not expose a deployment that runs on your personal subscription.

> **Privacy warning:** this provider sends the retrieved document excerpts and the question to
> Anthropic. Use only non-sensitive test documents. The service refuses to start with this provider
> unless `CLAUDE_CODE_PRIVACY_ACK=true` is set.

The CLI runs with all tools, MCP servers, skills and settings disabled, from an empty temporary
directory, with the prompt on stdin, so a malicious document cannot make it act on your machine.

Because the `claude` CLI lives on your computer, the RAG service runs on the host while the rest
stays in Docker:

```sh
# in .env: CLAUDE_CODE_PRIVACY_ACK=true
make up-claude-code      # Docker stack without the rag container
make run-rag-host        # rag service on the host with LLM_PROVIDER=claude-code
```

The gRPC port is protected by `INTERNAL_TOKEN`, since in this mode it listens on the host.

## Frontend

React + Vite + TypeScript + Tailwind CSS (`web/`). Sign in or register, upload PDF/DOCX files with
live indexing status (`processing` -> `ready`/`failed`), reindex or delete them, and chat with
streaming answers whose numbered citations list the source file and page.

```sh
cd web && npm install && npm run dev   # http://localhost:5173, proxies /api to localhost:8080
npm test                                # Vitest + Testing Library
```

Notes: the access token is kept in `sessionStorage` (cleared when the tab closes) and a rejected
token signs the user out. Model output is rendered as plain text, never as HTML.

## Run the whole stack

```sh
cp .env.example .env     # replace every CHANGE_ME value
make up                  # or: make up-gpu  (NVIDIA GPU for Ollama)
make pull-model          # once
```

Open http://localhost:3000. `make down` stops everything and keeps your data.
On a laptop RTX 5060 a warm answer takes about a second; the very first GPU load can take a
couple of minutes. Without a GPU, expect tens of seconds per answer.

## Changing the embedding model

Vectors from different models cannot be compared, so each model uses its own Qdrant collection
(`QDRANT_COLLECTION`). After changing `EMBEDDING_MODEL`, set a new collection name and press
**Reindex** on existing documents. The first indexing run downloads the model (about 470 MB).

If the API restarts while a document is being indexed, it is marked `failed` on the next start so
you can press **Reindex** (this assumes a single API instance). Citation numbers that do not match
a source are corrected or removed while the answer streams.
