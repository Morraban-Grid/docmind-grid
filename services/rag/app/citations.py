"""Remove citation numbers the model invented, while the answer is still streaming."""

import re
from collections.abc import Iterable, Iterator

_MARKER = re.compile(r"( ?)\[(\d+)\]")
# Text that could still turn into a marker once the next token arrives.
_PARTIAL = re.compile(r"(?: ?\[\d*| )$")


def fix_citations(tokens: Iterable[str], source_count: int) -> Iterator[str]:
    """Yield the tokens with markers outside 1..source_count corrected.

    With a single source an invalid number can only mean that source, so it becomes [1];
    with several it is removed. Brackets attached to a word, like ``items[0]``, are left alone.
    """
    pending = ""
    last = ""  # last character already emitted

    def repair(match: re.Match[str]) -> str:
        space, number = match.group(1), int(match.group(2))
        before = match.string[match.start() - 1] if match.start() else last
        attached = not space and before not in ("", " ", "\n", "]")
        if attached or 1 <= number <= source_count:
            return match.group(0)
        return f"{space}[1]" if source_count == 1 else ""

    for token in tokens:
        pending = _MARKER.sub(repair, pending + token)
        partial = _PARTIAL.search(pending)
        cut = partial.start() if partial else len(pending)
        if cut:
            yield pending[:cut]
            last = pending[cut - 1]
            pending = pending[cut:]
    if pending:
        yield pending
