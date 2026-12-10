import pytest

from app.citations import fix_citations


def run(text: str, count: int, size: int) -> str:
    tokens = [text[i : i + size] for i in range(0, len(text), size)]
    return "".join(fix_citations(tokens, count))


@pytest.mark.parametrize("size", [1, 2, 3, 100])  # markers split across tokens in every way
@pytest.mark.parametrize(
    ("text", "count", "expected"),
    [
        ("Fridays [2].", 1, "Fridays [1]."),
        ("A [1]. B [7].", 3, "A [1]. B."),
        ("A [0] B", 2, "A B"),
        ("Both [1][2] and [2][9].", 2, "Both [1][2] and [2]."),
        ("Use items[0] in code [1].", 1, "Use items[0] in code [1]."),
        ("Open [bracket and [12 left", 1, "Open [bracket and [12 left"),
        ("trailing space ", 1, "trailing space "),
    ],
)
def test_fix_citations(text: str, count: int, expected: str, size: int) -> None:
    assert run(text, count, size) == expected


def test_text_is_still_streamed_incrementally() -> None:
    stream = fix_citations(iter(["Hello ", "world"]), 1)
    assert next(stream) == "Hello"
