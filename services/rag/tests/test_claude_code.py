import json
import os
import stat
import sys
from types import SimpleNamespace

import grpc
import pytest

from app.gen import rag_pb2, rag_pb2_grpc
from app.grpc_server import TOKEN_HEADER, TokenInterceptor, build_server
from app.llm import ClaudeCodeProvider, LLMUnavailable, OllamaProvider, build_provider

FAKE_CLAUDE = """\
#!{python}
import json, os, sys
log = os.environ["FAKE_CLAUDE_LOG"]
stdin = sys.stdin.read()
json.dump({{"argv": sys.argv[1:], "cwd": os.getcwd(), "stdin": stdin}}, open(log, "w"))
mode = os.environ.get("FAKE_CLAUDE_MODE", "ok")
def ev(delta):
    print(json.dumps({{"type": "stream_event", "event": {{"type": "content_block_delta",
          "index": 0, "delta": delta}}}}), flush=True)
print(json.dumps({{"type": "system", "subtype": "init"}}), flush=True)
if mode == "hang":
    import time; time.sleep(30)
ev({{"type": "text_delta", "text": "Hello "}})
ev({{"type": "input_json_delta", "partial_json": "{{}}"}})
ev({{"type": "text_delta", "text": "world"}})
if mode == "error":
    print(json.dumps({{"type": "result", "is_error": True}}), flush=True)
elif mode != "no-result":
    print(json.dumps({{"type": "result", "subtype": "success", "is_error": False}}), flush=True)
"""


@pytest.fixture
def fake_claude(tmp_path, monkeypatch):
    path = tmp_path / "fake-claude"
    path.write_text(FAKE_CLAUDE.format(python=sys.executable))
    path.chmod(path.stat().st_mode | stat.S_IEXEC)
    log = tmp_path / "call.json"
    monkeypatch.setenv("FAKE_CLAUDE_LOG", str(log))
    return SimpleNamespace(path=str(path), log=log)


def provider(fake, **kw) -> ClaudeCodeProvider:
    return ClaudeCodeProvider(executable=fake.path, privacy_acknowledged=True, **kw)


def test_requires_privacy_acknowledgement() -> None:
    with pytest.raises(ValueError, match="Anthropic"):
        ClaudeCodeProvider()


def test_streams_only_text_deltas(fake_claude) -> None:
    assert list(provider(fake_claude).stream("SYS", "USER TEXT")) == ["Hello ", "world"]


def test_runs_locked_down_with_prompt_on_stdin(fake_claude) -> None:
    list(provider(fake_claude).stream("SYS PROMPT", "SECRET EXCERPT"))
    call = json.loads(fake_claude.log.read_text())
    argv = call["argv"]
    assert call["stdin"] == "SECRET EXCERPT"
    assert "SECRET EXCERPT" not in " ".join(argv)  # never visible in `ps`
    assert argv[argv.index("--tools") + 1] == ""  # no built-in tools
    for flag in ("--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence"):
        assert flag in argv
    assert argv[argv.index("--setting-sources") + 1] == ""
    assert argv[argv.index("--system-prompt") + 1] == "SYS PROMPT"
    assert (
        os.path.realpath(call["cwd"]).startswith(os.path.realpath("/tmp"))
        or "docmind-claude-" in call["cwd"]
    )
    assert not os.path.exists(call["cwd"])  # temp dir cleaned up


def test_cli_error_missing_binary_and_no_result(fake_claude, monkeypatch) -> None:
    monkeypatch.setenv("FAKE_CLAUDE_MODE", "error")
    with pytest.raises(LLMUnavailable):
        list(provider(fake_claude).stream("s", "u"))
    monkeypatch.setenv("FAKE_CLAUDE_MODE", "no-result")
    with pytest.raises(LLMUnavailable):
        list(provider(fake_claude).stream("s", "u"))
    missing = ClaudeCodeProvider(executable="definitely-not-installed", privacy_acknowledged=True)
    with pytest.raises(LLMUnavailable, match="not found"):
        list(missing.stream("s", "u"))


def test_hung_cli_is_killed_on_timeout(fake_claude, monkeypatch) -> None:
    monkeypatch.setenv("FAKE_CLAUDE_MODE", "hang")
    with pytest.raises(LLMUnavailable):
        list(provider(fake_claude, timeout=1).stream("s", "u"))


def test_build_provider_selection(fake_claude) -> None:
    base = {
        "ollama_url": "http://o", "ollama_model": "m", "claude_code_path": fake_claude.path,
        "claude_code_model": "sonnet", "claude_code_timeout": 5.0, "claude_code_privacy_ack": False,
    }  # fmt: skip
    assert isinstance(
        build_provider(SimpleNamespace(llm_provider="ollama", **base)), OllamaProvider
    )
    with pytest.raises(ValueError):
        build_provider(SimpleNamespace(llm_provider="claude-code", **base))
    ok = build_provider(
        SimpleNamespace(llm_provider="claude-code", **{**base, "claude_code_privacy_ack": True})
    )
    assert isinstance(ok, ClaudeCodeProvider)
    with pytest.raises(ValueError, match="unknown"):
        build_provider(SimpleNamespace(llm_provider="gpt", **base))


def test_grpc_requires_internal_token() -> None:
    with pytest.raises(ValueError):
        TokenInterceptor("short")

    token = "t" * 32
    server = build_server(indexing=None, query=None, port=0, internal_token=token)
    port = server.add_insecure_port("127.0.0.1:0")
    server.start()
    try:
        stub = rag_pb2_grpc.RagServiceStub(grpc.insecure_channel(f"127.0.0.1:{port}"))
        req = (
            rag_pb2.DeleteDocumentRequest()
        )  # invalid on purpose: reaching the handler gives INVALID_ARGUMENT
        for md in (None, [(TOKEN_HEADER, "wrong-token-value-123")]):
            with pytest.raises(grpc.RpcError) as exc:
                stub.DeleteDocument(req, metadata=md)
            assert exc.value.code() == grpc.StatusCode.UNAUTHENTICATED
        with pytest.raises(grpc.RpcError) as exc:  # streaming RPC is protected too
            list(stub.Query(rag_pb2.QueryRequest(user_id="u", question="q")))
        assert exc.value.code() == grpc.StatusCode.UNAUTHENTICATED
        with pytest.raises(grpc.RpcError) as exc:
            stub.DeleteDocument(req, metadata=[(TOKEN_HEADER, token)])
        assert (
            exc.value.code() == grpc.StatusCode.INVALID_ARGUMENT
        )  # authenticated, reached handler
    finally:
        server.stop(0)
