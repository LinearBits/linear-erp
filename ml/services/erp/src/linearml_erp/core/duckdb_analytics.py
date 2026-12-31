"""Optional DuckDB + Polars analytical query helpers for ERP ML tasks."""

from __future__ import annotations

import re
from dataclasses import dataclass
from typing import Any

_DOLLAR_TAG_RE = re.compile(r"\$[A-Za-z_][A-Za-z0-9_]*\$|\$\$")
_READ_ONLY_START_RE = re.compile(r"^(?:select|with)\b")


def _strip_sql_comments_and_validate(sql: str) -> str:
    """Strip SQL comments and enforce a single read-only SELECT/WITH statement."""
    out: list[str] = []
    i = 0
    n = len(sql)
    while i < n:
        ch = sql[i]
        nxt = sql[i + 1] if i + 1 < n else ""
        if ch == "-" and nxt == "-":
            end = sql.find("\n", i + 2)
            out.append(" ")
            i = n if end == -1 else end + 1
            continue
        if ch == "/" and nxt == "*":
            depth = 1
            i += 2
            while i < n and depth > 0:
                if sql[i] == "/" and i + 1 < n and sql[i + 1] == "*":
                    depth += 1
                    i += 2
                elif sql[i] == "*" and i + 1 < n and sql[i + 1] == "/":
                    depth -= 1
                    i += 2
                else:
                    i += 1
            if depth != 0:
                raise ValueError("Unterminated SQL block comment")
            out.append(" ")
            continue
        if ch == "'":
            start = i
            i += 1
            while i < n:
                if sql[i] == "'":
                    i += 1
                    if i < n and sql[i] == "'":
                        i += 1
                        continue
                    break
                i += 1
            out.append(sql[start:i])
            continue
        if ch == '"':
            start = i
            i += 1
            while i < n:
                if sql[i] == '"':
                    i += 1
                    if i < n and sql[i] == '"':
                        i += 1
                        continue
                    break
                i += 1
            out.append(sql[start:i])
            continue
        if ch == "$":
            tag_match = _DOLLAR_TAG_RE.match(sql, i)
            if tag_match:
                tag = tag_match.group(0)
                end = sql.find(tag, tag_match.end())
                if end == -1:
                    raise ValueError("Unterminated dollar-quoted SQL literal")
                out.append(sql[i : end + len(tag)])
                i = end + len(tag)
                continue
        if ch == ";":
            raise ValueError("Multi-statement SQL queries are not allowed")
        out.append(ch)
        i += 1
    cleaned = "".join(out).strip()
    if not cleaned:
        raise ValueError("SQL query must not be empty")
    normalized = cleaned.lstrip("(").lstrip().lower()
    if not _READ_ONLY_START_RE.match(normalized):
        raise ValueError("Only read-only SELECT/WITH queries are allowed")
    return cleaned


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
    cleaned_sql = _strip_sql_comments_and_validate(sql)

    duckdb = require_duckdb()
    conn = duckdb.connect(database=":memory:")
    try:
        conn.execute(f"SET memory_limit='{memory_limit.replace(chr(39), '')}'")
        conn.execute("SET enable_external_access=false")
        for name, frame in frames.items():
            if not name.isidentifier():
                raise ValueError(f"Invalid frame alias: {name!r}")
            conn.register(name, frame)
        relation = conn.sql(cleaned_sql)
        if analytics_capabilities().polars:
            return relation.pl()
        return relation.df()
    finally:
        conn.close()
