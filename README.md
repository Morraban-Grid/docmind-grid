# docmind-grid

[![CI](https://github.com/Morraban-Grid/docmind-grid/actions/workflows/ci.yml/badge.svg)](https://github.com/Morraban-Grid/docmind-grid/actions/workflows/ci.yml)
[![Security](https://github.com/Morraban-Grid/docmind-grid/actions/workflows/security.yml/badge.svg)](https://github.com/Morraban-Grid/docmind-grid/actions/workflows/security.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Ask questions about your own PDF and DOCX files and get streamed answers that cite the file and page
they came from. It is a Retrieval-Augmented Generation (RAG) system that runs entirely on your
machine with free, open-source tools.

![Chat with cited sources](docs/images/chat.png)

*Screenshot taken with made-up documents.*

## Features

- Accounts with JWT authentication; every user sees only their own documents
- PDF and DOCX upload with background indexing and live status
- Multilingual semantic search (documents and questions can be in different languages)
- Streaming answers with numbered citations (file, page, excerpt)
- Local LLM through Ollama on CPU or GPU, with an optional Claude Code provider

## Architecture

```mermaid
flowchart LR
    B[Browser<br/>React + TypeScript] -->|HTTP / SSE| N[Nginx]
    N -->|REST| A[API<br/>Go, Gin, GORM]
    A --> P[(PostgreSQL<br/>users, metadata)]
    A -->|files| M[(MinIO)]
    A -->|gRPC + token| R[RAG service<br/>Python]
    R -->|read files| M
    R -->|vectors| Q[(Qdrant)]
    R -->|prompt| L[Ollama<br/>or claude -p]
```

**Indexing.** The API validates and stores the file, answers immediately with `processing`, and asks
the RAG service to extract the text, split it into overlapping chunks (LangChain splitters), embed
them (`intfloat/multilingual-e5-small`) and save them in Qdrant.

**Querying.** The question is embedded, the closest chunks *of that user only* are retrieved, and the
model is asked to answer from those excerpts and cite them. Tokens travel from the model to the
browser over gRPC streaming and Server-Sent Events.

| Part | Technology |
| --- | --- |
| API | Go, Gin, GORM, `log/slog` |
| RAG service | Python, FastAPI, gRPC, sentence-transformers, pypdf, python-docx |
| Data | PostgreSQL, Qdrant, MinIO |
| LLM | Ollama (`llama3.2:3b`), optional Claude Code CLI |
| Frontend | React, Vite, TypeScript, Tailwind CSS |
| Delivery | Docker Compose, GitHub Actions, Gitleaks, CodeQL, Trivy |

## Quick start

Requirements: Docker with Compose, `make`, and about 8 GB of RAM.

```sh
cp .env.example .env     # replace every CHANGE_ME value (openssl rand -hex 24)
make up                  # CPU. With an NVIDIA GPU: make up-gpu
make pull-model          # once, about 2 GB
```

Open <http://localhost:3000>. The first document you index also downloads the embedding model
(about 470 MB). `make down` stops everything and keeps your data.

Answer times measured on a laptop: roughly 7-40 s on CPU, and about 1 s on an RTX 5060 once the
model is loaded (the very first GPU load can take a couple of minutes).

![Sign in](docs/images/sign-in.png)

## API

All endpoints except `health`, `register` and `login` require `Authorization: Bearer <token>`.

| Method | Path | Description |
| --- | --- | --- |
| GET | `/api/health` | Liveness check |
| POST | `/api/auth/register` | Create an account (`email`, `password` of 8-72 bytes) |
| POST | `/api/auth/login` | Returns a 1-hour access token |
| GET | `/api/me` | Current user |
| POST | `/api/documents` | Upload a PDF or DOCX (multipart field `file`) |
| GET | `/api/documents` | List your documents |
| GET | `/api/documents/{id}` | Get one document |
| POST | `/api/documents/{id}/reindex` | Index it again |
| DELETE | `/api/documents/{id}` | Delete the file, its metadata and its vectors |
| POST | `/api/query` | Ask a question: `{"question": "...", "top_k": 4}` |

`/api/query` streams Server-Sent Events: `sources` (first), `token` (repeated), then `done`, or
`error` if the stream breaks. The gRPC contract is in [`proto/rag.proto`](proto/rag.proto).

## Configuration

The main variables in `.env` (see [`.env.example`](.env.example)):

| Variable | Purpose |
| --- | --- |
| `JWT_SECRET` | Signs access tokens, at least 32 bytes |
| `INTERNAL_TOKEN` | Shared secret between API and RAG service, at least 16 characters |
| `RATE_LIMIT_AUTH_PER_MIN`, `RATE_LIMIT_QUERY_PER_MIN`, `MAX_CONCURRENT_QUERIES` | Defaults 10, 10 and 2 |
| `MAX_UPLOAD_MB` | Upload limit, default 10 (the web client also enforces 10) |
| `LLM_PROVIDER` | `ollama` (default) or `claude-code` |
| `OLLAMA_MODEL` | Default `llama3.2:3b` |

Each embedding model needs its own Qdrant collection (`QDRANT_COLLECTION`). After changing
`EMBEDDING_MODEL`, set a new collection name and reindex your documents.

## Security and privacy

- Passwords hashed with bcrypt (cost 12); login errors are the same for unknown email and wrong
  password (registration does report that an email is already taken)
- Uploads checked by file signature, not just extension, and stored under server-generated keys
- Another user's document returns `404`; vector searches always filter by owner
- Deleting removes vectors first, and fails if it cannot, so deleted text is never searchable
- Document text is treated as untrusted data in the prompt, and model output is rendered as text
- Login and registration are limited per client address and questions per user, with at most two
  answers in progress each; refused requests get `429` and `Retry-After`. The API only trusts the
  client address reported by Nginx, and is not published outside Docker
- gRPC calls require a shared token; Docker-published ports are bound to `127.0.0.1`
- Gitleaks, CodeQL and Trivy run in CI

This is a local portfolio project. Before exposing it to a network you would need TLS, token
revocation and rate limits shared between instances.

## Optional: Claude Code provider

Instead of Ollama, the RAG service can answer through the local `claude -p` CLI using your own
Claude subscription. It consumes your plan's usage and is meant for **personal, local use only**.

> **Privacy warning:** the question and the retrieved excerpts are sent to Anthropic. Use only
> non-sensitive test documents. The service refuses to start with this provider unless
> `CLAUDE_CODE_PRIVACY_ACK=true`.

The CLI runs with tools, MCP servers, skills and settings disabled, from an empty temporary
directory, with the prompt on stdin. Because it lives on your computer, the RAG service runs on the
host (set up its virtual environment first, see below). In this mode its gRPC port listens on your
machine's network interfaces and is protected by `INTERNAL_TOKEN`:

```sh
# in .env: CLAUDE_CODE_PRIVACY_ACK=true
make up-claude-code      # Docker stack without the rag container
make run-rag-host        # in another terminal
```

## Development

Requirements: Go (version in `services/api/go.mod`), Python 3.12, Node 22 and `uv`.

```sh
cd services/rag && python3 -m venv .venv && . .venv/bin/activate
pip install torch --index-url https://download.pytorch.org/whl/cpu
uv pip install -r pyproject.toml --group dev
deactivate && cd ../..

cd web && npm install && cd ..

make test                # Go, Python and web tests, plus the web build
make lint
```

For frontend work, `cd web && npm run dev` serves <http://localhost:5173> and proxies `/api` to
the running Docker stack (set `API_URL=http://localhost:8080` if you run the Go API directly). gRPC stubs are regenerated with `scripts/gen-proto-go.sh` and
`scripts/gen-proto-python.sh`.

## Database migrations

The schema lives in versioned SQL files under `services/api/internal/migrations/sql` (goose). They
are embedded in the API binary and applied on startup, under a database lock. To change the schema,
add a new numbered file; never edit one that has been applied. Migration tests need a disposable
PostgreSQL (`TEST_POSTGRES_DSN`, they drop its tables) and run in CI.

## Known limitations

- Scanned PDFs without a text layer are rejected (no OCR)
- `llama3.2:3b` can fail to answer in one language from a document written in another, even when
  retrieval finds the right passage
- Only the closest few chunks reach the model, so "summarize this whole document" gives a partial
  answer
- The relevance threshold is coarse: some unrelated questions reach the model, which is told to say
  it cannot find the answer
- No refresh tokens; rate limits live in memory and reset when the API restarts
- Recovery of interrupted indexing assumes a single API instance

## License

[MIT](LICENSE)
