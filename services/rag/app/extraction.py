"""Text extraction from PDF and DOCX files."""

import io
from dataclasses import dataclass

from docx import Document
from pypdf import PdfReader

PDF = "application/pdf"
DOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"


class UnsupportedContentType(ValueError):
    """Raised when a document type cannot be processed."""


@dataclass(frozen=True)
class Page:
    number: int  # 1-based
    text: str


def extract_pages(data: bytes, content_type: str) -> list[Page]:
    """Return non-empty pages of text. DOCX files have no page concept and yield one page."""
    if content_type == PDF:
        reader = PdfReader(io.BytesIO(data))
        pages = [Page(i, (p.extract_text() or "").strip()) for i, p in enumerate(reader.pages, 1)]
    elif content_type == DOCX:
        doc = Document(io.BytesIO(data))
        parts = [p.text for p in doc.paragraphs]
        for table in doc.tables:
            parts.extend(cell.text for row in table.rows for cell in row.cells)
        pages = [Page(1, "\n".join(t for t in parts if t.strip()).strip())]
    else:
        raise UnsupportedContentType(content_type)
    return [p for p in pages if p.text]
