"""Read-only access to documents stored in MinIO."""

from typing import Protocol

from minio import Minio


class ObjectReader(Protocol):
    def read(self, key: str, max_bytes: int) -> bytes: ...


class MinioReader:
    def __init__(self, client: Minio, bucket: str) -> None:
        self._client = client
        self._bucket = bucket

    def read(self, key: str, max_bytes: int) -> bytes:
        stat = self._client.stat_object(self._bucket, key)
        if stat.size is not None and stat.size > max_bytes:
            raise ValueError("object exceeds maximum allowed size")
        response = self._client.get_object(self._bucket, key)
        try:
            return response.read()
        finally:
            response.close()
            response.release_conn()
