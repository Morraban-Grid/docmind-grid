"""Split page text into overlapping chunks."""

from dataclasses import dataclass

from langchain_text_splitters import RecursiveCharacterTextSplitter

from app.extraction import Page


@dataclass(frozen=True)
class Chunk:
    index: int
    page: int
    text: str


def chunk_pages(pages: list[Page], chunk_size: int, chunk_overlap: int) -> list[Chunk]:
    splitter = RecursiveCharacterTextSplitter(chunk_size=chunk_size, chunk_overlap=chunk_overlap)
    chunks: list[Chunk] = []
    for page in pages:
        for text in splitter.split_text(page.text):
            chunks.append(Chunk(index=len(chunks), page=page.number, text=text))
    return chunks
