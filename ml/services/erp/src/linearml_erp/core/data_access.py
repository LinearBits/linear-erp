"""Tenant-scoped data loading with synthetic fallback.

Tasks call ``load_or_synthesize`` with their SQL (using ``:tenant_id`` /
``:company_id`` bind params). If the DB is unreachable or returns nothing and
``use_synthetic`` is on, a spec-shaped synthetic frame is returned so the whole
pipeline still runs.
"""

from __future__ import annotations

import contextvars

import pandas as pd

from linearml_erp.core.config import get_settings
from linearml_erp.core.db import DatabaseUnavailable, fetch_df
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.features.synthetic import (
    synthesize,
    synthesize_interactions,
    synthesize_timeseries,
)
from linearml_erp.core.logging import get_logger
from linearml_erp.core.tenancy import TenantCtx
from linearml_erp.core.validation import validate_frame

log = get_logger(__name__)

# Records whether the most recent load in this context came from "postgres" or
# "synthetic" so callers (e.g. training) can log/alert on synthetic fallback.
_LAST_SOURCE: contextvars.ContextVar[str] = contextvars.ContextVar(
    "ml_data_source", default="unknown"
)


def last_data_source() -> str:
    """Source of the most recent load in this context: postgres | synthetic."""
    return _LAST_SOURCE.get()


def mark_data_source(source: str) -> None:
    """Record the source of data a task loaded without these loaders."""
    _LAST_SOURCE.set(source)


def reset_data_source() -> None:
    """Forget the previous load's source: a run starts with none recorded.

    The context variable outlives a run on a worker thread (the CLI's train-all
    loop, the API's executor), so without this a task that records no source
    would report the previous task's.
    """
    _LAST_SOURCE.set("unknown")


_POOLED_NEEDS_BYPASS = (
    "a task without a tenant reads every tenant, which needs db.pooled_bypass_rls and a "
    "database role with BYPASSRLS; enable both, or run the task for one tenant"
)


def _pooled_without_bypass(ctx: TenantCtx) -> bool:
    db = get_settings().db
    return ctx.tenant_id is None and db.url.startswith("postgresql") and not db.pooled_bypass_rls


def _no_rows(ctx: TenantCtx, message: str) -> DatabaseUnavailable:
    return DatabaseUnavailable(_POOLED_NEEDS_BYPASS if _pooled_without_bypass(ctx) else message)


def _try_fetch(sql: str, ctx: TenantCtx, extra: dict | None = None) -> pd.DataFrame | None:
    if _pooled_without_bypass(ctx):
        # Tenant isolation honours no session setting: the query would match
        # no tenant rows and look like an empty table.
        log.error("data.pooled_without_bypass", detail=_POOLED_NEEDS_BYPASS)
        return None
    params = {**ctx.as_params(), **(extra or {})}
    try:
        df = fetch_df(sql, params)
    except DatabaseUnavailable:
        return None
    return df


def _validated(df: pd.DataFrame, spec: FeatureSpec) -> pd.DataFrame:
    """Optionally coerce/validate a loaded frame against the feature spec."""
    if get_settings().validate_data:
        return validate_frame(df, spec)
    return df


def load_or_synthesize(
    *,
    sql: str,
    ctx: TenantCtx,
    spec: FeatureSpec,
    kind: str = "binary",
    n_rows: int = 2000,
    seed: int = 42,
    extra_params: dict | None = None,
) -> pd.DataFrame:
    """Fetch a tabular frame; fall back to synthetic data shaped like ``spec``."""
    df = _try_fetch(sql, ctx, extra_params)
    if df is not None and not df.empty:
        _LAST_SOURCE.set("postgres")
        log.info("data.loaded", rows=len(df), source="postgres")
        return _validated(df, spec)
    if get_settings().use_synthetic:
        _LAST_SOURCE.set("synthetic")
        log.warning("data.synthetic", rows=n_rows, reason="empty_or_unavailable")
        return synthesize(spec, n_rows=n_rows, kind=kind, seed=seed)
    raise _no_rows(ctx, "No rows returned and synthetic fallback disabled")


def load_timeseries_or_synthesize(
    *,
    sql: str,
    ctx: TenantCtx,
    id_col: str,
    date_col: str,
    value_col: str,
    n_series: int = 30,
    length: int = 180,
    seed: int = 42,
    extra_params: dict | None = None,
) -> pd.DataFrame:
    df = _try_fetch(sql, ctx, extra_params)
    if df is not None and not df.empty:
        _LAST_SOURCE.set("postgres")
        log.info("data.loaded", rows=len(df), source="postgres", kind="timeseries")
        return df
    if get_settings().use_synthetic:
        _LAST_SOURCE.set("synthetic")
        log.warning("data.synthetic", kind="timeseries")
        return synthesize_timeseries(
            n_series=n_series,
            length=length,
            seed=seed,
            id_col=id_col,
            date_col=date_col,
            value_col=value_col,
        )
    raise _no_rows(ctx, "No timeseries rows and synthetic fallback disabled")


def load_interactions_or_synthesize(
    *,
    sql: str,
    ctx: TenantCtx,
    user_col: str,
    item_col: str,
    n_users: int = 400,
    n_items: int = 200,
    n_events: int = 8000,
    seed: int = 42,
    extra_params: dict | None = None,
) -> pd.DataFrame:
    df = _try_fetch(sql, ctx, extra_params)
    if df is not None and not df.empty:
        _LAST_SOURCE.set("postgres")
        log.info("data.loaded", rows=len(df), source="postgres", kind="interactions")
        return df
    if get_settings().use_synthetic:
        _LAST_SOURCE.set("synthetic")
        log.warning("data.synthetic", kind="interactions")
        return synthesize_interactions(
            n_users=n_users,
            n_items=n_items,
            n_events=n_events,
            seed=seed,
            user_col=user_col,
            item_col=item_col,
        )
    raise DatabaseUnavailable("No interaction rows and synthetic fallback disabled")
