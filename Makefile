COMPOSE_GPU = $(COMPOSE) -f deployments/docker-compose.gpu.yml

.PHONY: up-gpu pull-model up down test lint up-claude-code run-rag-host

COMPOSE = docker compose -f deployments/docker-compose.yml --env-file .env

up:
	$(COMPOSE) up -d --build

# Optional claude-code provider: Docker stack without the rag container, plus rag on the host.
up-claude-code:
	docker compose -f deployments/docker-compose.yml -f deployments/docker-compose.host-rag.yml --env-file .env up -d --build
	@echo "Now run 'make run-rag-host' in another terminal."

run-rag-host:
	cd services/rag && set -a && . ../../.env && set +a && \
	LLM_PROVIDER=claude-code QDRANT_URL=http://127.0.0.1:6333 MINIO_ENDPOINT=127.0.0.1:9000 \
	.venv/bin/uvicorn app.main:app --port 8000

# Same stack with Ollama on an NVIDIA GPU.
up-gpu:
	$(COMPOSE_GPU) up -d --build

pull-model:
	$(COMPOSE) exec ollama ollama pull llama3.2:3b

down:
	$(COMPOSE) down

test:
	cd services/api && go test ./...
	cd services/rag && .venv/bin/pytest -q
	cd web && npm test && npm run build

lint:
	cd services/api && go vet ./...
	cd services/rag && .venv/bin/ruff check .
	cd web && npm run lint
