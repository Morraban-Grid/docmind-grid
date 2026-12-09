#!/usr/bin/env bash
# Regenerates the Go gRPC stubs from proto/rag.proto.
# Requires protoc-gen-go and protoc-gen-go-grpc on PATH:
#   go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
#   go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
# protoc itself is taken from the grpcio-tools package in the RAG virtualenv.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:$(go env GOPATH)/bin"
OUT=services/api/internal/rag/pb
mkdir -p "$OUT"
services/rag/.venv/bin/python -m grpc_tools.protoc -I proto \
  --go_out="$OUT" --go_opt=paths=source_relative \
  --go-grpc_out="$OUT" --go-grpc_opt=paths=source_relative proto/rag.proto
