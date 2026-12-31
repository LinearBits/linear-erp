"""Optional DuckDB + Polars analytical query helpers for ERP ML tasks."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any


@dataclass(frozen=True)
class AnalyticsCapabilities:
    """Reports which optional columnar analytics engines are installed."""

    duckdb: bool
    polars: bool


def analytics_capabilities() -> AnalyticsCapabilities:
    """Probe optional DuckDB and Polars availability without importing heavy runtimes."""
    from importlib.util import find_spec

    return AnalyticsCapabilities(
        duckdb=find_spec("duckdb") is not None,
        polars=find_spec("polars") is not None,
    )


def require_duckdb() -> Any:
    """Import and return the duckdb module, raising an actionable error if missing."""
    try:
        import duckdb
    except ImportError as exc:
        raise RuntimeError(
            "DuckDB is not installed. "
            "Install with: uv sync --package linearml-erp --extra analytics"
        ) from exc
    return duckdb


def query_frames_sql(sql: str, frames: dict[str, Any], *, memory_limit: str = "256MB") -> Any:
    """Execute a read-only SQL query over named DataFrames/Arrow tables via in-memory DuckDB.

    Returns a Polars DataFrame when Polars is installed, otherwise a pandas DataFrame.
    """
    if not sql.strip():
        raise ValueError("SQL query must not be empty")
    normalized = sql.strip().lstrip("(").lower()
    if not (normalized.startswith("select") or normalized.startswith("with")):
        raise ValueError("Only read-only SELECT/WITH queries are allowed")

    duckdb = require_duckdb()
    conn = duckdb.connect(database=":memory:")
    try:
        conn.execute(f"SET memory_limit='{memory_limit.replace(chr(39), '')}'")
        conn.execute("SET enable_external_access=false")
        for name, frame in frames.items():
            if not name.isidentifier():
                raise ValueError(f"Invalid frame alias: {name!r}")
            conn.register(name, frame)
        relation = conn.sql(sql)
        if analytics_capabilities().polars:
            return relation.pl()
        return relation.df()
    finally:
        conn.close()
