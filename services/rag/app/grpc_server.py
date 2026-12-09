"""gRPC server exposing the RAG service to the Go API."""

import hmac
import logging
from concurrent import futures

import grpc

from app.extraction import UnsupportedContentType
from app.gen import rag_pb2, rag_pb2_grpc
from app.indexing import EmptyDocument, IndexingService
from app.llm import LLMUnavailable
from app.query import InvalidQuestion, QueryService

log = logging.getLogger(__name__)


class RagServicer(rag_pb2_grpc.RagServiceServicer):
    def __init__(self, indexing: IndexingService, query: QueryService) -> None:
        self._indexing = indexing
        self._query = query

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
        if not request.user_id:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "user_id required")
        try:
            for event in self._query.answer(request.user_id, request.question, request.top_k):
                yield rag_pb2.QueryChunk(
                    text=event.text,
                    sources=[
                        rag_pb2.Source(document_id=h.document_id, page=h.page, snippet=h.text[:300])
                        for h in event.sources
                    ],
                )
        except InvalidQuestion as exc:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, str(exc))
        except LLMUnavailable:
            log.exception("language model unavailable")
            context.abort(grpc.StatusCode.UNAVAILABLE, "language model unavailable")
        except Exception:
            log.exception("query failed")
            context.abort(grpc.StatusCode.INTERNAL, "query failed")


TOKEN_HEADER = "x-internal-token"
MIN_TOKEN_LENGTH = 16


class TokenInterceptor(grpc.ServerInterceptor):
    """Rejects calls that do not carry the shared internal token."""

    def __init__(self, token: str) -> None:
        if len(token) < MIN_TOKEN_LENGTH:
            raise ValueError(f"INTERNAL_TOKEN must be at least {MIN_TOKEN_LENGTH} characters")
        self._token = token.encode()

        def deny(_request, context):
            context.abort(grpc.StatusCode.UNAUTHENTICATED, "invalid internal token")

        self._deny = grpc.unary_unary_rpc_method_handler(deny)

    def intercept_service(self, continuation, handler_call_details):
        metadata = dict(handler_call_details.invocation_metadata or ())
        supplied = str(metadata.get(TOKEN_HEADER, "")).encode()
        if hmac.compare_digest(supplied, self._token):
            return continuation(handler_call_details)
        return self._deny


def build_server(
    indexing: IndexingService, query: QueryService, port: int, internal_token: str
) -> grpc.Server:
    server = grpc.server(
        futures.ThreadPoolExecutor(max_workers=4),
        interceptors=[TokenInterceptor(internal_token)],
    )
    rag_pb2_grpc.add_RagServiceServicer_to_server(RagServicer(indexing, query), server)
    server.add_insecure_port(f"[::]:{port}")
    return server
