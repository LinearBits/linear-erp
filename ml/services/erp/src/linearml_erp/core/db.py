"""Postgres access layer (read-only for the ERP; owns ``erp.ml_*`` prediction tables).

All engine creation is lazy so the package imports fine with no database. Data
pulls should go through ``linearml_erp.core.data_access`` which adds tenant scoping
and synthetic fallback.
"""

from __future__ import annotations

import re
import threading
from functools import lru_cache
from typing import Any

import pandas as pd
from sqlalchemy import Engine, create_engine, text
from sqlalchemy.exc import ProgrammingError

from linearml_erp.core.config import get_settings
from linearml_erp.core.logging import get_logger

log = get_logger(__name__)

_PG_IDENT_RE = re.compile(r"^[a-z_][a-z0-9_]{0,62}$")
_engine_lock = threading.Lock()


def _validate_pg_ident(value: str, *, kind: str) -> str:
    if not isinstance(value, str) or not _PG_IDENT_RE.fullmatch(value):
        raise ValueError(f"invalid Postgres {kind} identifier: {value!r}")
    return value


class DatabaseUnavailable(RuntimeError):
    """Raised when the ERP database can't be reached or queried."""


class SchemaError(RuntimeError):
    """Raised when an ERP SQL query fails due to a schema, column, or syntax error."""


@lru_cache(maxsize=1)
def _build_engine_cached() -> Engine:
    s = get_settings().db
    ml_schema = _validate_pg_ident(s.ml_schema, kind="schema")
    connect_args: dict[str, Any] = {}
    if s.url.startswith("postgresql"):
        connect_args = {
            "connect_timeout": s.connect_timeout,
            "options": (
                f"-c statement_timeout={s.statement_timeout_ms} -c search_path={ml_schema},public"
            ),
        }
    return create_engine(
        s.url,
        pool_pre_ping=True,
        pool_size=s.pool_size,
        connect_args=connect_args,
        future=True,
    )


def get_engine() -> Engine:
    with _engine_lock:
        return _build_engine_cached()


def _clear_engine_cache() -> None:
    with _engine_lock:
        _build_engine_cached.cache_clear()
        _bypass_role_checked.clear()


get_engine.cache_clear = _clear_engine_cache  # type: ignore[attr-defined]
get_engine.cache_info = _build_engine_cached.cache_info  # type: ignore[attr-defined]


def dispose_engine() -> None:
    """Dispose the cached SQLAlchemy engine if one has been initialized."""
    with _engine_lock:
        if _build_engine_cached.cache_info().currsize == 0:
            return
        engine = _build_engine_cached()
        _build_engine_cached.cache_clear()
        _bypass_role_checked.clear()
    engine.dispose()


def _apply_rls(conn: Any, tenant_id: str | None) -> None:
    """Set the ERP's RLS GUC for this transaction.

    The ERP enforces ``FORCE ROW LEVEL SECURITY`` with policies keyed on
    ``current_setting('app.tenant_id')``. We set it per-transaction so the
    read-only role only sees the requested tenant. Without a tenant the GUC is
    cleared: pooled (all-tenant) training sees every tenant only when
    ``pooled_bypass_rls`` is on and the role itself has BYPASSRLS, since no
    session setting lifts tenant isolation.
    """
    s = get_settings().db
    if not s.url.startswith("postgresql"):
        return
    ml_schema = _validate_pg_ident(s.ml_schema, kind="schema")
    if tenant_id:
        conn.execute(
            text(
                f"SELECT set_config('app.tenant_id', :tid, true), "
                f"set_config('search_path', '{ml_schema}, public', true)"
            ),
            {"tid": str(tenant_id)},
        )
        return
    conn.execute(
        text(
            f"SELECT set_config('app.tenant_id', '', true), "
            f"set_config('search_path', '{ml_schema}, public', true)"
        )
    )
    if s.pooled_bypass_rls:
        _require_bypass_role(conn, s.url)


_bypass_role_checked: set[str] = set()


def _require_bypass_role(conn: Any, url: str) -> None:
    """Fail pooled reads on a role row-level security still binds.

    Such a role would read no tenant rows at all, and a model trained on that
    looks healthy. Checked once per database URL.
    """
    with _engine_lock:
        if url in _bypass_role_checked:
            return
    bypasses = conn.execute(
        text("SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user")
    ).scalar()
    if not bypasses:
        raise PermissionError(
            "db.pooled_bypass_rls needs a database role with BYPASSRLS: "
            "no session setting lifts the ERP's tenant isolation"
        )
    with _engine_lock:
        _bypass_role_checked.add(url)


def fetch_df(sql: str, params: dict[str, Any] | None = None) -> pd.DataFrame:
    """Run a SELECT and return a DataFrame.

    Opens a transaction so ``SET LOCAL``-style RLS scoping applies to the query.
    SQL syntax/schema failures (``ProgrammingError``) raise :class:`SchemaError`
    so broken queries are not silently masked as an unreachable database; all
    other failures raise :class:`DatabaseUnavailable`.
    """
    params = params or {}
    try:
        with get_engine().begin() as conn:
            _apply_rls(conn, params.get("tenant_id"))
            return pd.read_sql(text(sql), conn, params=params)
    except ProgrammingError as exc:
        log.error("db.schema_error", error=str(exc))
        raise SchemaError(str(exc)) from exc
    except Exception as exc:
        log.warning("db.fetch_failed", error=str(exc))
        raise DatabaseUnavailable(str(exc)) from exc


def execute(
    sql: str,
    params: dict[str, Any] | None = None,
    *,
    tenant_id: str | None = None,
) -> None:
    resolved_tenant_id = tenant_id
    if resolved_tenant_id is None and isinstance(params, dict):
        raw_tid = params.get("tenant_id")
        resolved_tenant_id = None if raw_tid is None else str(raw_tid)
    with get_engine().begin() as conn:
        _apply_rls(conn, resolved_tenant_id)
        conn.execute(text(sql), params or {})


def executemany(
    sql: str,
    rows: list[dict[str, Any]],
    *,
    tenant_id: str | None = None,
) -> int:
    """Run a parameterised INSERT/UPDATE for many rows in one transaction.

    Used by the opt-in ERP writeback adapters where we need explicit ``CAST``s
    (uuid/jsonb/vector) that pandas ``to_sql`` can't express. Rejects batches
    whose row ``tenant_id`` conflicts with an explicit ``tenant_id``; when
    ``tenant_id`` is omitted, groups rows by ``tenant_id`` and applies RLS per
    tenant inside the transaction. Returns the rows the database changed: an
    update of a record that is gone changes none.
    """
    if not rows:
        return 0
    if tenant_id is not None:
        resolved = str(tenant_id)
        for row in rows:
            raw_tid = row.get("tenant_id")
            if raw_tid is not None and str(raw_tid) != "" and str(raw_tid) != resolved:
                raise ValueError(
                    f"executemany batch mixes tenant_id {raw_tid!r} with explicit "
                    f"tenant_id {resolved!r}"
                )
        with get_engine().begin() as conn:
            _apply_rls(conn, resolved)
            changed = conn.execute(text(sql), rows).rowcount
        return changed if changed >= 0 else len(rows)

    grouped: dict[str | None, list[dict[str, Any]]] = {}
    for row in rows:
        raw_tid = row.get("tenant_id")
        key = None if raw_tid is None or str(raw_tid) == "" else str(raw_tid)
        grouped.setdefault(key, []).append(row)

    total = 0
    with get_engine().begin() as conn:
        for group_tid, group_rows in grouped.items():
            _apply_rls(conn, group_tid)
            changed = conn.execute(text(sql), group_rows).rowcount
            total += changed if changed >= 0 else len(group_rows)
    return total


def ensure_ml_schema(schema: str | None = None) -> None:
    """Create the ML-owned schema if it doesn't exist.

    The lookup comes first because ``CREATE SCHEMA IF NOT EXISTS`` asks for the
    CREATE privilege on the database even when the schema is there.
    """
    target = _validate_pg_ident(schema or get_settings().db.ml_schema, kind="schema")
    with get_engine().begin() as conn:
        found = conn.execute(
            text("SELECT 1 FROM pg_namespace WHERE nspname = :schema"), {"schema": target}
        ).scalar()
        if not found:
            conn.execute(text(f'CREATE SCHEMA "{target}"'))


# The prediction columns whose type is not that of the value sent for them.
_ML_COLUMN_CASTS = {"tenant_id": "uuid", "payload": "jsonb"}


def write_df(
    df: pd.DataFrame, table: str, schema: str | None = None, *, tenant_id: str | None = None
) -> int:
    """Append a DataFrame to a table of the ML-owned schema. Returns row count.

    The table's row-level security accepts only rows of ``app.tenant_id``, so
    the insert runs in ``tenant_id``'s scope.
    """
    if df.empty:
        return 0
    target_schema = _validate_pg_ident(schema or get_settings().db.ml_schema, kind="schema")
    target_table = _validate_pg_ident(table, kind="table")
    columns = [_validate_pg_ident(str(c), kind="column") for c in df.columns]
    values = ", ".join(
        f"CAST(:{c} AS {_ML_COLUMN_CASTS[c]})" if c in _ML_COLUMN_CASTS else f":{c}"
        for c in columns
    )
    names = ", ".join(f'"{c}"' for c in columns)
    ensure_ml_schema(target_schema)
    return executemany(
        f'INSERT INTO "{target_schema}"."{target_table}" ({names}) VALUES ({values})',
        df.astype(object).where(df.notna(), None).to_dict(orient="records"),
        tenant_id=tenant_id,
    )
