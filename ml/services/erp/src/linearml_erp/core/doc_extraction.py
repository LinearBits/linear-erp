"""Optional Docling + RapidOCR + Instructor document extraction contract."""

from __future__ import annotations

from dataclasses import dataclass
from importlib.util import find_spec
from pathlib import Path
from typing import Any


@dataclass(frozen=True)
class DocExtractionCapabilities:
    """Reports which optional document extraction libraries are installed."""

    docling: bool
    rapidocr: bool
    instructor: bool


def doc_extraction_capabilities() -> DocExtractionCapabilities:
    """Probe optional Docling, RapidOCR, and Instructor availability."""
    return DocExtractionCapabilities(
        docling=find_spec("docling") is not None,
        rapidocr=find_spec("rapidocr_onnxruntime") is not None,
        instructor=find_spec("instructor") is not None,
    )


def extract_document_markdown(source: Path) -> str:
    """Convert a PDF/image/office document to Markdown via Docling when installed."""
    path = Path(source)
    if not path.is_file():
        raise FileNotFoundError(f"Document not found: {path}")
    try:
        from docling.document_converter import DocumentConverter
    except ImportError as exc:
        raise RuntimeError(
            "Docling is not installed. Install with: uv sync --package linearml-erp --extra docs"
        ) from exc
    converter = DocumentConverter()
    result = converter.convert(str(path))
    return result.document.export_to_markdown()


def build_instructor_client(base_client: Any, *, mode: str = "json") -> Any:
    """Wrap an OpenAI-compatible client with Instructor structured outputs."""
    try:
        import instructor
    except ImportError as exc:
        raise RuntimeError(
            "Instructor is not installed. Install with: uv sync --package linearml-erp --extra docs"
        ) from exc
    resolved_mode = instructor.Mode.JSON if mode.lower() == "json" else instructor.Mode.TOOLS
    return instructor.from_openai(base_client, mode=resolved_mode)
