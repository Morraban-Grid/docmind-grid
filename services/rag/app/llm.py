"""LLM providers. Ollama is the default and keeps everything local."""

import json
import logging
import shutil
import subprocess
import tempfile
import threading
from collections.abc import Iterator
from typing import Protocol

import httpx

log = logging.getLogger(__name__)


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


class ClaudeCodeProvider:
    """Optional provider that shells out to the local `claude -p` CLI.

    It uses the user's existing Claude subscription and is meant for personal, local use only.
    Retrieved document excerpts are sent to Anthropic, so use non-sensitive documents.
    The CLI runs with every tool, MCP server, skill and settings source disabled, from an empty
    temporary directory, and the prompt is passed on stdin (never in the process arguments).
    """

    def __init__(
        self,
        *,
        executable: str = "claude",
        model: str = "sonnet",
        timeout: float = 180.0,
        privacy_acknowledged: bool = False,
    ) -> None:
        if not privacy_acknowledged:
            raise ValueError(
                "the claude-code provider sends document excerpts to Anthropic; "
                "set CLAUDE_CODE_PRIVACY_ACK=true to confirm you only use non-sensitive documents"
            )
        self._executable = executable
        self._model = model
        self._timeout = timeout
        log.warning("claude-code provider enabled: document excerpts are sent to Anthropic")

    def _command(self, path: str, system: str) -> list[str]:
        return [
            path,
            "-p",
            "--output-format", "stream-json",
            "--verbose",
            "--include-partial-messages",
            "--model", self._model,
            "--tools", "",
            "--strict-mcp-config",
            "--disable-slash-commands",
            "--no-session-persistence",
            "--setting-sources", "",
            "--system-prompt", system,
        ]  # fmt: skip

    def stream(self, system: str, user: str) -> Iterator[str]:
        path = shutil.which(self._executable)
        if path is None:
            raise LLMUnavailable("the claude CLI was not found on PATH")

        with tempfile.TemporaryDirectory(prefix="docmind-claude-") as workdir:
            try:
                proc = subprocess.Popen(
                    self._command(path, system),
                    stdin=subprocess.PIPE,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.DEVNULL,
                    cwd=workdir,
                    text=True,
                )
            except OSError as exc:
                raise LLMUnavailable("could not start the claude CLI") from exc

            timer = threading.Timer(self._timeout, proc.kill)
            timer.start()
            try:
                try:
                    assert proc.stdin is not None
                    proc.stdin.write(user)
                    proc.stdin.close()
                except OSError as exc:
                    raise LLMUnavailable("claude CLI closed its input early") from exc
                yield from self._read(proc)
            finally:
                timer.cancel()
                if proc.poll() is None:
                    proc.kill()
                proc.wait()

    @staticmethod
    def _read(proc: subprocess.Popen) -> Iterator[str]:
        assert proc.stdout is not None
        finished = False
        for line in proc.stdout:
            line = line.strip()
            if not line:
                continue
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                continue
            kind = event.get("type")
            if kind == "stream_event":
                delta = event.get("event", {}).get("delta", {})
                if delta.get("type") == "text_delta" and delta.get("text"):
                    yield delta["text"]
            elif kind == "result":
                finished = True
                if event.get("is_error"):
                    raise LLMUnavailable("the claude CLI reported an error")
        if not finished:
            raise LLMUnavailable("the claude CLI ended without a result")


def build_provider(settings) -> LLMProvider:
    """Create the configured provider. Ollama is the default."""
    if settings.llm_provider == "ollama":
        return OllamaProvider(settings.ollama_url, settings.ollama_model)
    if settings.llm_provider == "claude-code":
        return ClaudeCodeProvider(
            executable=settings.claude_code_path,
            model=settings.claude_code_model,
            timeout=settings.claude_code_timeout,
            privacy_acknowledged=settings.claude_code_privacy_ack,
        )
    raise ValueError(f"unknown LLM_PROVIDER: {settings.llm_provider!r}")
