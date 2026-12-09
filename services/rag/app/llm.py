"""LLM providers. Ollama is the default and keeps everything local."""

import json
from collections.abc import Iterator
from typing import Protocol

import httpx


class LLMUnavailable(RuntimeError):
    """Raised when the language model cannot be reached or returns an error."""


class LLMProvider(Protocol):
    def stream(self, system: str, user: str) -> Iterator[str]: ...


class OllamaProvider:
    def __init__(
        self,
        base_url: str,
        model: str,
        *,
        timeout: float = 120.0,
        client: httpx.Client | None = None,
    ) -> None:
        self._url = base_url.rstrip("/") + "/api/chat"
        self._model = model
        self._client = client or httpx.Client(timeout=httpx.Timeout(timeout, connect=5.0))

    def stream(self, system: str, user: str) -> Iterator[str]:
        payload = {
            "model": self._model,
            "stream": True,
            "options": {"temperature": 0.2},
            "messages": [
                {"role": "system", "content": system},
                {"role": "user", "content": user},
            ],
        }
        try:
            with self._client.stream("POST", self._url, json=payload) as response:
                if response.status_code != 200:
                    response.read()
                    raise LLMUnavailable(f"ollama returned HTTP {response.status_code}")
                for line in response.iter_lines():
                    if not line:
                        continue
                    data = json.loads(line)
                    if "error" in data:
                        raise LLMUnavailable("ollama reported an error")
                    token = data.get("message", {}).get("content", "")
                    if token:
                        yield token
                    if data.get("done"):
                        return
        except (httpx.HTTPError, json.JSONDecodeError) as exc:
            raise LLMUnavailable("could not reach the language model") from exc
