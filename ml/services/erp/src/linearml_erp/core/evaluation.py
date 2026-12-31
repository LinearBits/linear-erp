"""Metric helpers (numpy-only so evaluation needs no extra deps).

ERP-specific regression/forecast helpers stay here. Classification helpers that
overlap the hub kit are re-exported from ``linearml_core.evaluation`` so both
stacks share one beats-baseline / calibration vocabulary.
"""

from __future__ import annotations

import numpy as np

# Shared hub evaluation surface (re-export for ERP callers / gradual collapse).
from linearml_core.evaluation import (  # noqa: F401
    beats_baseline,
    binary_metrics,
    calibration_table,
    multiclass_metrics,
    time_split,
)


def _safe(a: np.ndarray) -> np.ndarray:
    return np.asarray(a, dtype="float64").ravel()


def regression_metrics(y_true: np.ndarray, y_pred: np.ndarray) -> dict[str, float]:
    yt, yp = _safe(y_true), _safe(y_pred)
    err = yp - yt
    mae = float(np.mean(np.abs(err)))
    rmse = float(np.sqrt(np.mean(err**2)))
    nonzero = np.abs(yt) >= 1e-9
    mape = (
        float(np.mean(np.abs(err[nonzero]) / np.abs(yt[nonzero])) * 100.0)
        if np.any(nonzero)
        else float("nan")
    )
    ss_res = float(np.sum(err**2))
    ss_tot = float(np.sum((yt - yt.mean()) ** 2)) or 1e-9
    r2 = 1.0 - ss_res / ss_tot
    return {"mae": mae, "rmse": rmse, "mape": mape, "r2": r2}


def forecast_metrics(y_true: np.ndarray, y_pred: np.ndarray) -> dict[str, float]:
    yt, yp = _safe(y_true), _safe(y_pred)
    smape = float(np.mean(2.0 * np.abs(yp - yt) / (np.abs(yt) + np.abs(yp) + 1e-9)) * 100.0)
    m = regression_metrics(yt, yp)
    m["smape"] = smape
    return m


def _auc(y_true: np.ndarray, y_score: np.ndarray) -> float:
    yt = _safe(y_true).astype(int)
    ys = _safe(y_score)
    pos = ys[yt == 1]
    neg = ys[yt == 0]
    if len(pos) == 0 or len(neg) == 0:
        return float("nan")
    # Mann-Whitney ranks: tied scores share their average rank, so a tie
    # counts as half a win whatever order the rows came in.
    order = np.argsort(ys, kind="mergesort")
    _, first, counts = np.unique(ys[order], return_index=True, return_counts=True)
    ranks = np.empty(len(ys), dtype="float64")
    ranks[order] = np.repeat(first + (counts + 1) / 2.0, counts)
    auc = (ranks[yt == 1].sum() - len(pos) * (len(pos) + 1) / 2) / (len(pos) * len(neg))
    return float(auc)


def classification_metrics(
    y_true: np.ndarray, y_prob: np.ndarray, threshold: float = 0.5
) -> dict[str, float]:
    yt = _safe(y_true).astype(int)
    yp = _safe(y_prob)
    pred = (yp >= threshold).astype(int)
    tp = int(np.sum((pred == 1) & (yt == 1)))
    tn = int(np.sum((pred == 0) & (yt == 0)))
    fp = int(np.sum((pred == 1) & (yt == 0)))
    fn = int(np.sum((pred == 0) & (yt == 1)))
    acc = (tp + tn) / max(len(yt), 1)
    precision = tp / max(tp + fp, 1)
    recall = tp / max(tp + fn, 1)
    f1 = 2 * precision * recall / max(precision + recall, 1e-9)
    return {
        "accuracy": acc,
        "precision": precision,
        "recall": recall,
        "f1": f1,
        "auc": _auc(yt, yp),
    }


def accuracy_multiclass(y_true: np.ndarray, y_pred_class: np.ndarray) -> dict[str, float]:
    yt = _safe(y_true).astype(int)
    yp = _safe(y_pred_class).astype(int)
    return {"accuracy": float(np.mean(yt == yp))}


def ndcg_at_k(
    y_true: np.ndarray,
    y_score: np.ndarray,
    groups: np.ndarray,
    k: int = 10,
) -> float:
    """Mean NDCG@k over query groups (binary or graded relevance)."""
    yt = _safe(y_true)
    ys = _safe(y_score)
    grp = np.asarray(groups)
    if len(yt) == 0 or k <= 0:
        return float("nan")
    scores: list[float] = []
    for g in np.unique(grp):
        mask = grp == g
        rel = yt[mask]
        score = ys[mask]
        if rel.max() <= 0:
            continue
        order = np.argsort(-score)[:k]
        gains = rel[order]
        discounts = 1.0 / np.log2(np.arange(2, len(gains) + 2))
        dcg = float(np.sum(gains * discounts))
        ideal = np.sort(rel)[::-1][:k]
        idcg = float(np.sum(ideal * discounts[: len(ideal)]))
        if idcg > 0:
            scores.append(dcg / idcg)
    return float(np.mean(scores)) if scores else float("nan")
