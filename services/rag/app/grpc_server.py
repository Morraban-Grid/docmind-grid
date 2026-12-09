"""gRPC server exposing the RAG service to the Go API."""

import logging
from concurrent import futures

import grpc

from app.extraction import UnsupportedContentType
from app.gen import rag_pb2, rag_pb2_grpc
from app.indexing import EmptyDocument, IndexingService

log = logging.getLogger(__name__)


class RagServicer(rag_pb2_grpc.RagServiceServicer):
    def __init__(self, indexing: IndexingService) -> None:
        self._indexing = indexing

    def IndexDocument(self, request, context):
        if not (request.document_id and request.user_id and request.object_key):
            context.abort(
                grpc.StatusCode.INVALID_ARGUMENT, "document_id, user_id and object_key required"
            )
        try:
            count = self._indexing.index_document(
                request.user_id, request.document_id, request.object_key, request.content_type
            )
        except UnsupportedContentType:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "unsupported content type")
        except EmptyDocument as exc:
            context.abort(grpc.StatusCode.FAILED_PRECONDITION, str(exc))
        except Exception:
            log.exception("indexing failed", extra={"document_id": request.document_id})
            context.abort(grpc.StatusCode.INTERNAL, "indexing failed")
        return rag_pb2.IndexDocumentResponse(chunks_indexed=count)

    def DeleteDocument(self, request, context):
        if not (request.document_id and request.user_id):
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "document_id and user_id required")
        try:
            self._indexing.delete_document(request.user_id, request.document_id)
        except Exception:
            log.exception("delete failed", extra={"document_id": request.document_id})
            context.abort(grpc.StatusCode.INTERNAL, "delete failed")
        return rag_pb2.DeleteDocumentResponse()

    def Query(self, request, context):
        context.abort(grpc.StatusCode.UNIMPLEMENTED, "Query is not implemented yet")


def build_server(indexing: IndexingService, port: int) -> grpc.Server:
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=4))
    rag_pb2_grpc.add_RagServiceServicer_to_server(RagServicer(indexing), server)
    server.add_insecure_port(f"[::]:{port}")
    return server
