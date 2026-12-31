"""Persist predictions.

Two destinations:

* **Safe default** — the ``erp.ml_*`` prediction tables (``erp`` schema, ``ml_``
  prefix; or a Parquet file when the DB is unavailable). Nothing in the ERP's
  business tables is touched.
* **Opt-in ERP adapters** — when ``settings.write_to_erp`` is true, predictions
  are routed by each task's ``output_target`` into the ERP's own tables
  (``ai_predictions``, ``customers.ai_segment*``, pgvector embedding columns).
  These require a WRITABLE role and are never used unless explicitly enabled,
  so read-only deployments stay read-only.

Dispatch is keyed on ``output_target``; unknown ERP targets fall back to the
safe ml schema so a mislabelled task can never fail a scoring run.
"""

from __future__ import annotations

import json
import math
from datetime import UTC, datetime
from typing import Any
from uuid import uuid4

import pandas as pd

from linearml_erp.core import db
from linearml_erp.core.config import get_settings
from linearml_erp.core.logging import get_logger
from linearml_erp.core.schemas import Predictions
from linearml_erp.core.tenancy import TenantCtx

log = get_logger(__name__)


# --------------------------------------------------------------------------- #
# Small value helpers (numpy/pandas -> JSON/DB-safe scalars).
# --------------------------------------------------------------------------- #
def _num(v: Any) -> float | None:
    """Coerce to a finite float or ``None`` (NaN/inf/non-numeric -> None)."""
    if v is None:
        return None
    try:
        f = float(v)
    except (TypeError, ValueError):
        return None
    return None if (math.isnan(f) or math.isinf(f)) else f


def _jsonable(v: Any) -> Any:
    if v is None or isinstance(v, (str, bool, int)):
        return v
    if isinstance(v, float):
        return None if (math.isnan(v) or math.isinf(v)) else v
    item = getattr(v, "item", None)  # numpy scalar -> python scalar
    if callable(item):
        try:
            return _jsonable(item())
        except Exception:  # pragma: no cover - defensive
            return str(v)
    return str(v)


def _text_id(v: Any) -> str | None:
    """A record id as text; a missing one stays missing, not the text ``nan``."""
    return None if pd.isna(v) else str(v)


def _payload(rec: dict[str, Any]) -> str:
    return json.dumps({k: _jsonable(v) for k, v in rec.items()}, default=str)


def _new_id(prefix: str) -> str:
    return f"{prefix}_{uuid4().hex}"


def _guess_entity_col(
    df: pd.DataFrame,
    *,
    preferred: tuple[str, ...] = (),
) -> str | None:
    for col in preferred:
        if col in df.columns:
            return col
    for col in ("customer_id", "id"):
        if col in df.columns:
            return col
    candidates = [
        c for c in df.columns if c.endswith("_id") and c not in ("tenant_id", "company_id")
    ]
    return candidates[0] if candidates else None


def _vector_literal(vec: Any) -> str | None:
    """Render an embedding as a pgvector text literal ``[a,b,c]``."""
    if vec is None:
        return None
    if isinstance(vec, str):
        return vec  # already '[...]' from TextEmbeddingTask
    try:
        return json.dumps([float(x) for x in vec])
    except (TypeError, ValueError):
        return None


# --------------------------------------------------------------------------- #
# Safe default: the ml-owned schema (Parquet fallback).
# --------------------------------------------------------------------------- #
def _ml_table(target: str | None) -> str:
    if target:
        name: str | None = None
        if target.startswith(("erp.ml_", "ml.")):
            name = target.split(".", 1)[1]
        if name and name.isidentifier():
            return name if name.startswith("ml_") else f"ml_{name}"
    return "ml_predictions"


def _normalize(task: str, preds: Predictions, ctx: TenantCtx) -> pd.DataFrame:
    df = preds.frame.reset_index(drop=True)
    entity_col = _guess_entity_col(df)
    entity_ids = df[entity_col].map(_text_id) if entity_col else pd.Series(df.index.astype(str))
    value = df[preds.value_col] if preds.value_col in df.columns else pd.NA
    score = df[preds.score_col] if preds.score_col and preds.score_col in df.columns else pd.NA
    payloads = df.to_dict(orient="records")
    return pd.DataFrame(
        {
            "task": task,
            "tenant_id": ctx.tenant_id,
            "company_id": ctx.company_id,
            "entity_type": entity_col or "row",
            "entity_id": entity_ids,
            "value": value,
            "score": score,
            "payload": [_payload(p) for p in payloads],
            "created_at": datetime.now(UTC),
        }
    )


def _write_ml(task: str, preds: Predictions, ctx: TenantCtx, target: str | None) -> dict[str, Any]:
    """Write to ``erp.ml_*`` with a Parquet fallback if the DB is unavailable."""
    table = _ml_table(target)
    norm = _normalize(task, preds, ctx)
    try:
        n = db.write_df(norm, table, tenant_id=ctx.tenant_id)
        dest = f"{get_settings().db.ml_schema}.{table}"
        log.info("writeback.db", task=task, rows=n, dest=dest)
        return {"destination": dest, "rows": n}
    except Exception as exc:
        # One file per scope and run: another tenant's run, or the next one,
        # must not overwrite predictions that never reached the database.
        stamp = datetime.now(UTC).strftime("%Y%m%dT%H%M%S%fZ")
        path = get_settings().data_path(
            "artifacts", "predictions", ctx.artifact_scope or "global", f"{task}-{stamp}.parquet"
        )
        norm.to_parquet(path, index=False)
        log.warning("writeback.parquet", task=task, path=str(path), error=str(exc))
        return {"destination": str(path), "rows": len(norm)}


# --------------------------------------------------------------------------- #
# Dispatch.
# --------------------------------------------------------------------------- #
def write(
    task: str,
    preds: Predictions,
    ctx: TenantCtx,
    output_target: str = "erp.ml_predictions",
) -> dict[str, Any]:
    """Persist predictions, routing by ``output_target``.

    The safe ``erp.ml_*`` tables are always used unless ``settings.write_to_erp``
    is on and the target names an ERP destination. ERP adapter failures fall
    back to ``erp.ml_*`` so scoring never crashes on a writeback error.
    """
    target = output_target or "erp.ml_predictions"
    if get_settings().write_to_erp and not target.startswith(("erp.ml_", "ml.")):
        try:
            return _write_erp(task, preds, ctx, target)
        except Exception as exc:
            log.warning("writeback.erp_failed", task=task, target=target, error=str(exc))
    return _write_ml(task, preds, ctx, target)


def _write_erp(task: str, preds: Predictions, ctx: TenantCtx, target: str) -> dict[str, Any]:
    if target == "ai_predictions":
        return to_ai_predictions(task, preds, ctx)
    if target.startswith("customers.ai_segment"):
        return to_customer_segments(task, preds, ctx)
    if target == "pgvector":
        return to_pgvector(task, preds, ctx)
    # Unknown ERP target (e.g. products.attributes, expenses): stay safe.
    return _write_ml(task, preds, ctx, target)


# --------------------------------------------------------------------------- #
# Opt-in ERP adapters (require a writable role; guarded by settings.write_to_erp).
# --------------------------------------------------------------------------- #
_AI_PREDICTIONS_SQL = """
INSERT INTO ai_predictions
    (id, tenant_id, company_id, prediction_type, target_entity_type, target_entity_id,
     predicted_value, confidence, raw_payload, status, is_sample, version, created_at, updated_at)
VALUES
    (:id, CAST(:tenant_id AS uuid), :company_id, :prediction_type, :target_entity_type,
     :target_entity_id, :predicted_value, :confidence, CAST(:raw_payload AS jsonb),
     :status, false, 1, now(), now())
"""


def to_ai_predictions(task: str, preds: Predictions, ctx: TenantCtx) -> dict[str, Any]:
    """INSERT rows into the ERP ``ai_predictions`` table."""
    df = preds.frame.reset_index(drop=True)
    dest = "ai_predictions"
    if df.empty:
        return {"destination": dest, "rows": 0}
    entity_col = _guess_entity_col(df)
    rows: list[dict[str, Any]] = []
    for rec in df.to_dict(orient="records"):
        eid = _text_id(rec.get(entity_col)) if entity_col else None
        rows.append(
            {
                "id": _new_id("mlp"),
                "tenant_id": ctx.tenant_id,
                "company_id": ctx.company_id,
                "prediction_type": task,
                "target_entity_type": entity_col or "row",
                "target_entity_id": eid,
                "predicted_value": _num(rec.get(preds.value_col)),
                "confidence": _num(rec.get(preds.score_col)) if preds.score_col else None,
                "raw_payload": _payload(rec),
                "status": "generated",
            }
        )
    n = db.executemany(_AI_PREDICTIONS_SQL, rows, tenant_id=ctx.tenant_id)
    log.info("writeback.ai_predictions", task=task, rows=n)
    return {"destination": dest, "rows": n}


_CUSTOMER_SEGMENT_UPDATE = """
UPDATE customers AS c
SET ai_segment            = CAST(:segment_json AS jsonb),
    ai_segment_name       = :segment_name,
    ai_segment_confidence = :confidence,
    updated_at            = now()
WHERE c.id = :customer_id
  AND (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
"""


def to_customer_segments(task: str, preds: Predictions, ctx: TenantCtx) -> dict[str, Any]:
    """UPDATE ``customers.ai_segment*`` from a clustering task's labels."""
    df = preds.frame.reset_index(drop=True)
    dest = "customers.ai_segment*"
    if df.empty:
        return {"destination": dest, "rows": 0}
    id_col = _guess_entity_col(df, preferred=("customer_id", "id")) or "customer_id"
    rows: list[dict[str, Any]] = []
    for rec in df.to_dict(orient="records"):
        cid = _text_id(rec.get(id_col))
        cluster = _num(rec.get(preds.value_col))
        if cid is None or cluster is None:
            continue
        label = int(cluster)
        dist = _num(rec.get(preds.score_col)) if preds.score_col else None
        confidence = (
            round(1.0 / (1.0 + dist), 4)
            if dist is not None and math.isfinite(dist) and dist >= 0
            else None
        )
        rows.append(
            {
                "customer_id": cid,
                "tenant_id": ctx.tenant_id,
                "company_id": ctx.company_id,
                "segment_name": f"Segment {label}",
                "confidence": confidence,
                "segment_json": json.dumps(
                    {
                        "cluster": label,
                        "distance": dist,
                        "method": "autoencoder_kmeans",
                        "task": task,
                    }
                ),
            }
        )
    n = db.executemany(_CUSTOMER_SEGMENT_UPDATE, rows, tenant_id=ctx.tenant_id)
    log.info("writeback.customer_segments", task=task, rows=n)
    return {"destination": dest, "rows": n}


_PGVECTOR_UPDATE = """
UPDATE {table} AS t
SET embedding  = CAST(:embedding AS vector),
    updated_at = now()
WHERE t.id = :entity_id
  AND (CAST(:tenant_id AS uuid) IS NULL OR t.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR t.company_id = CAST(:company_id AS text))
"""

# Only these tables carry a pgvector ``embedding`` column in the ERP.
_PGVECTOR_TABLES = {"products", "customers"}


def to_pgvector(
    task: str, preds: Predictions, ctx: TenantCtx, table: str = "products"
) -> dict[str, Any]:
    """UPDATE a pgvector ``embedding`` column (default ``products``)."""
    if table not in _PGVECTOR_TABLES:
        raise ValueError(f"pgvector writeback not supported for table '{table}'")
    df = preds.frame.reset_index(drop=True)
    dest = f"{table}.embedding"
    if df.empty:
        return {"destination": dest, "rows": 0}
    preferred = (f"{table[:-1]}_id", "id")
    id_col = _guess_entity_col(df, preferred=preferred) or "id"
    vec_col = preds.value_col if preds.value_col in df.columns else "embedding"
    rows: list[dict[str, Any]] = []
    for rec in df.to_dict(orient="records"):
        eid = _text_id(rec.get(id_col))
        literal = _vector_literal(rec.get(vec_col))
        if eid is None or literal is None:
            continue
        rows.append(
            {
                "entity_id": eid,
                "tenant_id": ctx.tenant_id,
                "company_id": ctx.company_id,
                "embedding": literal,
            }
        )
    n = db.executemany(_PGVECTOR_UPDATE.format(table=table), rows, tenant_id=ctx.tenant_id)
    log.info("writeback.pgvector", task=task, rows=n, table=table)
    return {"destination": dest, "rows": n}
