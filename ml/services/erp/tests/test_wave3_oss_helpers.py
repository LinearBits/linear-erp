"""Focused tests for optional Wave 3 ERP ML adapters."""

from __future__ import annotations

from pathlib import Path

import pytest

from linearml_erp.core.doc_extraction import (
    doc_extraction_capabilities,
    extract_document_markdown,
)
from linearml_erp.core.duckdb_analytics import (
    analytics_capabilities,
    query_frames_sql,
)
from linearml_erp.core.onnx_inference import (
    embed_texts_fastembed,
    inference_capabilities,
    load_onnx_session,
)


def test_capability_probes_return_booleans() -> None:
    ac = analytics_capabilities()
    dc = doc_extraction_capabilities()
    ic = inference_capabilities()
    assert isinstance(ac.duckdb, bool) and isinstance(ac.polars, bool)
    assert isinstance(dc.docling, bool) and isinstance(dc.rapidocr, bool)
    assert isinstance(dc.instructor, bool)
    assert isinstance(ic.onnxruntime, bool) and isinstance(ic.fastembed, bool)
    assert isinstance(ic.lightgbm, bool)


def test_query_frames_sql_rejects_empty_and_write_queries() -> None:
    with pytest.raises(ValueError, match="empty"):
        query_frames_sql("   ", {})
    with pytest.raises(ValueError, match="read-only"):
        query_frames_sql("DELETE FROM t", {})


def test_doc_and_onnx_missing_files_raise_file_not_found(tmp_path: Path) -> None:
    missing = tmp_path / "missing.pdf"
    with pytest.raises(FileNotFoundError):
        extract_document_markdown(missing)
    with pytest.raises(FileNotFoundError):
        load_onnx_session(tmp_path / "missing.onnx")


def test_fastembed_empty_input_short_circuits() -> None:
    assert embed_texts_fastembed([]) == []
