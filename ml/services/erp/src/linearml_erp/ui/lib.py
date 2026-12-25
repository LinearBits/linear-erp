"""Pure, testable helpers for the Streamlit hub.

All non-trivial logic lives here (never inside the page scripts) so it can be
unit-tested without a running Streamlit server. Functions are grouped as:

* **Catalog** — build the task overview table from the registry + local model
  metadata (``task_overview_df``, ``trained_map``, ``latest_metrics``).
* **Predictions** — discover ``ml_*`` tables in the ``erp`` schema and build a safe, parameterised
  SELECT (``list_ml_tables``, ``predictions_sql``, ``load_predictions``). The
  table/schema names are validated as SQL identifiers (they can't be bound
  parameters), which blocks injection.
* **Links / status** — browser-facing dashboard URLs and a DB health probe
  (``external_links``, ``db_reachable``).
* **Hub overview** — best-effort HTTP probes of the sibling pad/resume
  services (``hub_overview``), so the "Hub Overview" page can show models
  across every service in the hub, not just this one.
"""

from __future__ import annotations

import json
import urllib.error
import urllib.request
from datetime import date, datetime
from typing import Any

import pandas as pd

from linearml_erp.core import db, registry
from linearml_erp.core.config import Settings, get_settings
from linearml_erp.core.registry_tasks import all_tasks, by_domain, get_task

# The normalised columns written by writeback._normalize into erp.ml_<table>.
PREDICTION_COLUMNS = [
    "task",
    "tenant_id",
    "company_id",
    "entity_type",
    "entity_id",
    "value",
    "score",
    "payload",
    "created_at",
]


# --------------------------------------------------------------------------- #
# Catalog
# --------------------------------------------------------------------------- #
def _archetype(cls: type) -> str:
    """Name of the archetype base a concrete task inherits from."""
    mro = cls.__mro__
    return mro[1].__name__ if len(mro) > 1 else cls.__name__


def latest_metrics(name: str) -> dict[str, Any]:
    """Metrics dict from a task's latest model metadata (``{}`` if untrained)."""
    version_dir = registry.latest_dir(name)
    if version_dir is None:
        return {}
    return registry.read_metadata(version_dir).get("metrics", {})


def trained_map() -> dict[str, bool]:
    """Map task name -> whether a trained model version exists locally."""
    return {name: registry.latest_dir(name) is not None for name in all_tasks()}


def _fmt_metrics(metrics: dict[str, Any]) -> str:
    parts = []
    for k, v in metrics.items():
        try:
            parts.append(f"{k}={float(v):.3g}")
        except (TypeError, ValueError):
            parts.append(f"{k}={v}")
    return ", ".join(parts) if parts else "—"


def task_overview_df() -> pd.DataFrame:
    """One row per registered task: domain, title, archetype, versions, metrics."""
    rows: list[dict[str, Any]] = []
    for name, cls in all_tasks().items():
        versions = registry.list_versions(name)
        metrics = latest_metrics(name)
        rows.append(
            {
                "domain": cls.domain,
                "task": name,
                "title": cls.title,
                "archetype": _archetype(cls),
                "writes_to": cls.output_target,
                "versions": len(versions),
                "trained": bool(versions),
                "latest_metrics": _fmt_metrics(metrics),
            }
        )
    if not rows:
        return pd.DataFrame(
            columns=[
                "domain",
                "task",
                "title",
                "archetype",
                "writes_to",
                "versions",
                "trained",
                "latest_metrics",
            ]
        )
    return pd.DataFrame(rows).sort_values(["domain", "task"]).reset_index(drop=True)


def domain_counts() -> pd.DataFrame:
    """Task count per domain (for the home-page chart)."""
    rows = [{"domain": d, "tasks": len(names)} for d, names in by_domain().items()]
    return pd.DataFrame(rows).sort_values("tasks", ascending=False).reset_index(drop=True)


def task_info(name: str) -> dict[str, Any]:
    """Full task metadata (delegates to BaseTask.info)."""
    return get_task(name).info()


# --------------------------------------------------------------------------- #
# Predictions (erp.ml_* tables)
# --------------------------------------------------------------------------- #
def _safe_identifier(value: str, *, what: str) -> str:
    """Return ``value`` iff it's a bare SQL identifier, else raise.

    Table/schema names can't be passed as bind parameters, so they're
    interpolated into the query text. Restricting them to ``str.isidentifier``
    (letters/digits/underscore, no dots/quotes/spaces/semicolons) blocks SQL
    injection through this path.
    """
    if not isinstance(value, str) or not value.isidentifier():
        raise ValueError(f"unsafe {what} name: {value!r}")
    return value


def predictions_sql(
    table: str = "ml_predictions",
    *,
    task: str | None = None,
    tenant_id: str | None = None,
    company_id: str | None = None,
    since: date | datetime | None = None,
    limit: int = 1000,
    schema: str | None = None,
) -> tuple[str, dict[str, Any]]:
    """Build a parameterised SELECT over ``<schema>.<table>`` with optional filters.

    Returns ``(sql, params)``. ``table`` and ``schema`` are validated as SQL
    identifiers; all filter values are bound parameters. Ordered newest-first.
    """
    schema = _safe_identifier(schema or get_settings().db.ml_schema, what="schema")
    table = _safe_identifier(table, what="table")

    clauses: list[str] = ["TRUE"]
    params: dict[str, Any] = {}
    if task:
        clauses.append("task = :task")
        params["task"] = task
    if tenant_id:
        clauses.append("tenant_id = :tenant_id")
        params["tenant_id"] = tenant_id
    if company_id:
        clauses.append("company_id = :company_id")
        params["company_id"] = company_id
    if since is not None:
        clauses.append("created_at >= :since")
        params["since"] = since.isoformat() if isinstance(since, (date, datetime)) else since

    limit = max(1, min(int(limit), 100_000))
    params["limit"] = limit
    where = " AND ".join(clauses)
    sql = f'SELECT * FROM "{schema}"."{table}" WHERE {where} ORDER BY created_at DESC LIMIT :limit'
    return sql, params


def list_ml_tables() -> list[str]:
    """ML prediction tables present in the configured schema (``["ml_predictions"]`` fallback)."""
    schema = get_settings().db.ml_schema
    try:
        df = db.fetch_df(
            "SELECT table_name FROM information_schema.tables "
            "WHERE table_schema = :schema AND table_name LIKE 'ml\\_%' ESCAPE '\\' "
            "ORDER BY table_name",
            {"schema": schema},
        )
        tables = [str(t) for t in df["table_name"].tolist()] if not df.empty else []
        return tables or ["ml_predictions"]
    except Exception:
        return ["ml_predictions"]


def load_predictions(
    table: str = "ml_predictions",
    *,
    task: str | None = None,
    tenant_id: str | None = None,
    company_id: str | None = None,
    since: date | datetime | None = None,
    limit: int = 1000,
) -> pd.DataFrame:
    """Run :func:`predictions_sql` and return the rows (empty frame on error)."""
    sql, params = predictions_sql(
        table,
        task=task,
        tenant_id=tenant_id,
        company_id=company_id,
        since=since,
        limit=limit,
    )
    try:
        return db.fetch_df(sql, params)
    except Exception:
        return pd.DataFrame(columns=PREDICTION_COLUMNS)


# --------------------------------------------------------------------------- #
# Chart data (pure transforms over a predictions frame)
# --------------------------------------------------------------------------- #
def _to_float(v: Any) -> float | None:
    """Coerce to a finite float, else None (NaN/inf/non-numeric -> None)."""
    try:
        f = float(v)
    except (TypeError, ValueError):
        return None
    return None if (f != f or f in (float("inf"), float("-inf"))) else f


def _parse_payload(payload: Any) -> dict[str, Any]:
    """Best-effort parse of a stored payload cell into a dict."""
    if isinstance(payload, dict):
        return payload
    if isinstance(payload, str):
        try:
            data = json.loads(payload)
        except (TypeError, ValueError):
            return {}
        return data if isinstance(data, dict) else {}
    return {}


def top_n_frame(df: pd.DataFrame, by: str, n: int = 15) -> pd.DataFrame:
    """Top-``n`` rows by numeric column ``by``, labelled by ``entity_id``.

    Powers the ranked / recommendation bar chart. Returns an empty frame when
    the required columns are absent or nothing is numeric.
    """
    if by not in df.columns or "entity_id" not in df.columns:
        return pd.DataFrame(columns=["entity_id", by])
    out = df[["entity_id", by]].copy()
    out[by] = pd.to_numeric(out[by], errors="coerce")
    out = out.dropna(subset=[by])
    if out.empty:
        return pd.DataFrame(columns=["entity_id", by])
    return out.nlargest(max(1, int(n)), by).reset_index(drop=True)


def forecast_frame(df: pd.DataFrame) -> pd.DataFrame:
    """Explode per-row ``payload['forecast']`` arrays into (entity_id, step, value).

    Forecast tasks stash their horizon list in the payload; flattening it lets
    the UI draw one line per series. Empty frame when no row carries a forecast.
    """
    cols = ["entity_id", "step", "value"]
    if "payload" not in df.columns:
        return pd.DataFrame(columns=cols)
    rows: list[dict[str, Any]] = []
    for _, rec in df.iterrows():
        steps = _parse_payload(rec.get("payload")).get("forecast")
        if not isinstance(steps, list):
            continue
        entity = str(rec.get("entity_id", ""))
        for i, raw in enumerate(steps):
            val = _to_float(raw)
            if val is not None:
                rows.append({"entity_id": entity, "step": i, "value": val})
    return pd.DataFrame(rows, columns=cols)


# --------------------------------------------------------------------------- #
# Links / status
# --------------------------------------------------------------------------- #
def external_links(settings: Settings | None = None) -> list[tuple[str, str, str]]:
    """(label, url, help) for each linked OSS dashboard, browser-facing."""
    ui = (settings or get_settings()).ui
    return [
        ("MLflow", ui.mlflow_url, "Experiments & model registry"),
        ("Prefect", ui.prefect_url, "Scheduled train / score / monitor flows"),
        ("Label Studio", ui.label_studio_url, "Data labeling"),
        ("MinIO", ui.minio_url, "Artifact storage console"),
        ("API docs", f"{ui.api_url.rstrip('/')}/docs", "FastAPI serving (OpenAPI)"),
    ]


def db_reachable() -> bool:
    """True if a trivial query against the configured DB succeeds."""
    try:
        db.fetch_df("SELECT 1 AS ok")
        return True
    except Exception:
        return False


# --------------------------------------------------------------------------- #
# Hub overview — live status of the sibling pad/resume services
# --------------------------------------------------------------------------- #
def _fetch_json(url: str, *, timeout: float = 2.0) -> dict[str, Any] | list[Any] | None:
    """GET ``url`` and parse JSON; ``None`` on any network/parse failure.

    Best-effort by design — a sibling service being down must never break the
    hub UI, so every failure mode (timeout, connection refused, non-JSON body)
    collapses to ``None`` rather than raising.
    """
    try:
        with urllib.request.urlopen(url, timeout=timeout) as resp:
            return json.loads(resp.read().decode("utf-8"))
    except (urllib.error.URLError, TimeoutError, ValueError, OSError):
        return None


def sibling_service_status(
    name: str, base_url: str, *, ready_path: str = "/readyz"
) -> dict[str, Any]:
    """Best-effort reachability + readiness probe for a sibling hub service."""
    base = base_url.rstrip("/")
    detail = _fetch_json(f"{base}{ready_path}")
    return {
        "service": name,
        "base_url": base,
        "reachable": detail is not None,
        "detail": detail if isinstance(detail, dict) else {},
    }


def hub_overview() -> dict[str, dict[str, Any]]:
    """Live status + model/task catalog for pad, erp (self), and resume.

    Each entry is ``{service, base_url, reachable, detail, catalog}``.
    ``catalog`` shape differs per service (pad: list of trained models; erp:
    this process's own task count; resume: parser/format descriptors) since
    each service keeps its own train/predict contract — see the hub README.
    """
    ui = get_settings().ui

    pad = sibling_service_status("pad", ui.pad_url)
    pad["catalog"] = _fetch_json(f"{ui.pad_url.rstrip('/')}/models") if pad["reachable"] else []

    resume = sibling_service_status("resume", ui.resume_url)
    if resume["reachable"]:
        resume["catalog"] = {
            "parsers": _fetch_json(f"{ui.resume_url.rstrip('/')}/api/parsers"),
            "formats": _fetch_json(f"{ui.resume_url.rstrip('/')}/api/formats"),
        }
    else:
        resume["catalog"] = {"parsers": None, "formats": None}

    n_tasks = len(all_tasks())
    erp = {
        "service": "erp",
        "base_url": ui.api_url,
        "reachable": True,  # this Streamlit process runs inside the erp service
        "detail": {"n_tasks": n_tasks},
        "catalog": n_tasks,
    }

    return {"pad": pad, "erp": erp, "resume": resume}
