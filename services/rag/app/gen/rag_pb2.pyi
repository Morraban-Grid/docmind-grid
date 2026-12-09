from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class IndexDocumentRequest(_message.Message):
    __slots__ = ("document_id", "user_id", "object_key", "content_type")
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    OBJECT_KEY_FIELD_NUMBER: _ClassVar[int]
    CONTENT_TYPE_FIELD_NUMBER: _ClassVar[int]
    document_id: str
    user_id: str
    object_key: str
    content_type: str
    def __init__(self, document_id: _Optional[str] = ..., user_id: _Optional[str] = ..., object_key: _Optional[str] = ..., content_type: _Optional[str] = ...) -> None: ...

class IndexDocumentResponse(_message.Message):
    __slots__ = ("chunks_indexed",)
    CHUNKS_INDEXED_FIELD_NUMBER: _ClassVar[int]
    chunks_indexed: int
    def __init__(self, chunks_indexed: _Optional[int] = ...) -> None: ...

class DeleteDocumentRequest(_message.Message):
    __slots__ = ("document_id", "user_id")
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    document_id: str
    user_id: str
    def __init__(self, document_id: _Optional[str] = ..., user_id: _Optional[str] = ...) -> None: ...

class DeleteDocumentResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class QueryRequest(_message.Message):
    __slots__ = ("user_id", "question", "top_k")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    QUESTION_FIELD_NUMBER: _ClassVar[int]
    TOP_K_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    question: str
    top_k: int
    def __init__(self, user_id: _Optional[str] = ..., question: _Optional[str] = ..., top_k: _Optional[int] = ...) -> None: ...

class Source(_message.Message):
    __slots__ = ("document_id", "page", "snippet")
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    SNIPPET_FIELD_NUMBER: _ClassVar[int]
    document_id: str
    page: int
    snippet: str
    def __init__(self, document_id: _Optional[str] = ..., page: _Optional[int] = ..., snippet: _Optional[str] = ...) -> None: ...

class QueryChunk(_message.Message):
    __slots__ = ("text", "sources")
    TEXT_FIELD_NUMBER: _ClassVar[int]
    SOURCES_FIELD_NUMBER: _ClassVar[int]
    text: str
    sources: _containers.RepeatedCompositeFieldContainer[Source]
    def __init__(self, text: _Optional[str] = ..., sources: _Optional[_Iterable[_Union[Source, _Mapping]]] = ...) -> None: ...
