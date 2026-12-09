#!/usr/bin/env bash
# Regenerates the Python gRPC stubs from proto/rag.proto.
set -euo pipefail
cd "$(dirname "$0")/.."
OUT=services/rag/app/gen
mkdir -p "$OUT"
services/rag/.venv/bin/python -m grpc_tools.protoc -I proto \
  --python_out="$OUT" --grpc_python_out="$OUT" --pyi_out="$OUT" proto/rag.proto
# grpc_tools emits an absolute import; make it package-relative.
sed -i 's/^import rag_pb2 as/from . import rag_pb2 as/' "$OUT/rag_pb2_grpc.py"
touch "$OUT/__init__.py"
