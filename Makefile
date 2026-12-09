.PHONY: up down test lint

COMPOSE = docker compose -f deployments/docker-compose.yml --env-file .env

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

test:
	cd services/api && go test ./...
	cd services/rag && .venv/bin/pytest -q
	cd web && npm run build

lint:
	cd services/api && go vet ./...
	cd services/rag && .venv/bin/ruff check .
	cd web && npm run lint
