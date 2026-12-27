"""Data/prediction drift monitoring via Evidently (with a numpy fallback)."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import pandas as pd

from linearml_erp.core.logging import get_logger

log = get_logger(__name__)

SCORE_BASELINE_FILE = "score_baseline.json"
# Mean shift that flags drift of a probability-like score (every value in [0, 1]).
PREDICTION_MEAN_ABS_THRESHOLD = 0.15
# Any other prediction (amounts, ETAs, forecast sums, cluster distances) drifts
# when its mean moves by this many baseline standard deviations (or, for a
# constant baseline, by this share of the baseline mean).
PREDICTION_MEAN_SCALED_THRESHOLD = 0.5
# Rows the train-time score baseline is computed on.
SCORE_BASELINE_ROWS = 500


def drift_report(reference: pd.DataFrame, current: pd.DataFrame, out_html: Path) -> dict[str, Any]:
    """Generate an Evidently drift report if available; else a summary dict.

    Always returns a small summary and, when Evidently is installed, also writes
    an interactive HTML report to ``out_html``.
    """
    out_html.parent.mkdir(parents=True, exist_ok=True)
    try:
        from evidently.metric_preset import DataDriftPreset
        from evidently.report import Report

        report = Report(metrics=[DataDriftPreset()])
        report.run(reference_data=reference, current_data=current)
        report.save_html(str(out_html))
        result = report.as_dict()
        drift = result.get("metrics", [{}])[0].get("result", {})
        summary = {
            "n_drifted": drift.get("number_of_drifted_columns"),
            "share_drifted": drift.get("share_of_drifted_columns"),
            "html": str(out_html),
        }
        log.info("monitoring.evidently", **{k: v for k, v in summary.items() if k != "html"})
        return summary
    except Exception as exc:
        log.info("monitoring.fallback", error=str(exc))
        return _numeric_drift(reference, current)


def drift_for_task(task: Any, ctx: Any, preds: Any | None = None) -> dict[str, Any]:
    """Compare a task's training reference sample against fresh data.

    When ``preds`` is provided and a train-time ``score_baseline.json`` exists,
    also compares prediction-mean shift vs that baseline.
    """
    from linearml_erp.core import registry
    from linearml_erp.core.config import get_settings

    artifact_scope = getattr(ctx, "artifact_scope", None)
    version_dir = registry.latest_dir(task.name, scope=artifact_scope)
    if version_dir is None:
        return {"error": "no trained model", "monitor_ok": False}
    ref_path = version_dir / "reference.parquet"
    if not ref_path.exists():
        return {"error": "no reference sample", "monitor_ok": False}
    reference = pd.read_parquet(ref_path)
    current = task.prepare_scoring_data(ctx).frame
    cols = [c for c in reference.columns if c in current.columns]
    out = get_settings().data_path(
        "artifacts",
        "monitoring",
        artifact_scope or "global",
        f"{task.name}.html",
    )
    summary = drift_report(reference[cols], current[cols], out)
    summary["task"] = task.name
    summary["monitor_ok"] = True
    if preds is not None:
        score_drift = prediction_mean_drift(preds, version_dir)
        summary.update(score_drift)
        if score_drift.get("prediction_mean_drifted"):
            summary["monitor_ok"] = False
    return summary


def baseline_sample(ds: Any, rows: int = SCORE_BASELINE_ROWS, seed: int = 0) -> pd.DataFrame:
    """Rows the score baseline is computed on, drawn from the whole frame.

    A time series keeps whole series (its forecast needs each one's recent
    window); other frames take a seeded random sample, since the first rows of
    a sorted frame are not typical of it.
    """
    frame = ds.frame
    if len(frame) <= rows:
        return frame
    if getattr(ds, "kind", None) == "timeseries":
        ids = [c for c in getattr(ds.spec, "id_cols", []) if c in frame.columns]
        if not ids:
            return frame
        series = frame[ids[0]].drop_duplicates()
        average = max(len(frame) // max(len(series), 1), 1)
        keep = series.sample(n=min(len(series), max(rows // average, 1)), random_state=seed)
        return frame[frame[ids[0]].isin(keep)]
    return frame.sample(n=rows, random_state=seed).sort_index()


def write_score_baseline(version_dir: Path, preds: Any) -> None:
    """Persist train/sample prediction statistics for later score-drift checks."""
    col, values = _prediction_values(preds)
    if col is None or values is None:
        return
    payload = {
        "column": col,
        "mean": float(values.mean()),
        "std": float(values.std(ddof=0)),
        "bounded": bool(values.between(0.0, 1.0).all()),
    }
    (version_dir / SCORE_BASELINE_FILE).write_text(json.dumps(payload, indent=2))


def prediction_mean_drift(preds: Any, version_dir: Path) -> dict[str, Any]:
    """Compare current prediction mean vs stored train baseline (if present)."""
    baseline_path = Path(version_dir) / SCORE_BASELINE_FILE
    if not baseline_path.is_file():
        return {"prediction_mean_baseline": None}
    try:
        baseline = json.loads(baseline_path.read_text())
        base_mean = float(baseline["mean"])
        base_col = str(baseline.get("column") or "")
        base_std = baseline.get("std")
        base_std = None if base_std is None else float(base_std)
        bounded = baseline.get("bounded")
    except (OSError, KeyError, TypeError, ValueError) as exc:
        log.error("monitoring.score_baseline_bad", path=str(baseline_path), error=str(exc))
        return {"prediction_mean_baseline": None, "monitor_ok": False}

    col, values = _prediction_values(preds, preferred=base_col or None)
    if col is None or values is None:
        return {"prediction_mean_baseline": base_mean}
    cur_mean = float(values.mean())
    if bounded is None:
        # A baseline written before the statistics were kept: judge by range.
        bounded = 0.0 <= base_mean <= 1.0 and bool(values.between(0.0, 1.0).all())
    delta = abs(cur_mean - base_mean)
    if bounded:
        threshold = PREDICTION_MEAN_ABS_THRESHOLD
    else:
        scale = base_std if base_std else abs(base_mean)
        threshold = PREDICTION_MEAN_SCALED_THRESHOLD * (scale or 1.0)
    return {
        "prediction_mean_baseline": base_mean,
        "prediction_mean_current": cur_mean,
        "prediction_mean_abs_delta": float(delta),
        "prediction_mean_threshold": float(threshold),
        "prediction_mean_drifted": delta > threshold,
        "prediction_mean_column": col,
    }


def _prediction_values(
    preds: Any, preferred: str | None = None
) -> tuple[str | None, pd.Series | None]:
    frame = getattr(preds, "frame", None)
    if frame is None or not isinstance(frame, pd.DataFrame) or frame.empty:
        return None, None
    candidates: list[str] = []
    if preferred and preferred in frame.columns:
        candidates.append(preferred)
    score_col = getattr(preds, "score_col", None)
    value_col = getattr(preds, "value_col", None)
    for col in (score_col, value_col, "score", "prediction", "confidence"):
        if col and col in frame.columns and col not in candidates:
            candidates.append(str(col))
    for col in candidates:
        series = pd.to_numeric(frame[col], errors="coerce").dropna()
        if len(series) == 0:
            continue
        if not pd.api.types.is_numeric_dtype(series):
            continue
        return col, series.astype(float)
    return None, None


def _numeric_drift(reference: pd.DataFrame, current: pd.DataFrame) -> dict[str, Any]:
    """Simple population-shift check on shared numeric columns (|z| of means)."""
    shared = [
        c
        for c in reference.columns
        if c in current.columns and pd.api.types.is_numeric_dtype(reference[c])
    ]
    drifted = 0
    details: dict[str, float] = {}
    for c in shared:
        r, cur = reference[c].dropna(), current[c].dropna()
        if len(r) < 5 or len(cur) < 5:
            continue
        std = r.std() or 1e-9
        z = abs(cur.mean() - r.mean()) / std
        details[c] = float(z)
        if z > 2.0:
            drifted += 1
    return {
        "n_drifted": drifted,
        "share_drifted": drifted / max(len(shared), 1),
        "z_scores": details,
    }
