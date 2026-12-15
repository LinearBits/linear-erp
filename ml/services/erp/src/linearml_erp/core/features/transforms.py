"""Reusable feature-engineering transforms shared across tasks."""

from __future__ import annotations

import numpy as np
import pandas as pd


def add_calendar_features(df: pd.DataFrame, date_col: str) -> pd.DataFrame:
    """Add day-of-week / month / is_weekend from a date column."""
    out = df.copy()
    dt = pd.to_datetime(out[date_col], errors="coerce")
    out["dow"] = dt.dt.dayofweek.astype("float32")
    out["month"] = dt.dt.month.astype("float32")
    out["day"] = dt.dt.day.astype("float32")
    out["is_weekend"] = (dt.dt.dayofweek >= 5).astype("float32")
    # Periodic encodings for sequence models (extra LSTM channels).
    radians = 2.0 * np.pi * out["dow"] / 7.0
    out["dow_sin"] = np.sin(radians).astype("float32")
    out["dow_cos"] = np.cos(radians).astype("float32")
    return out


def calendar_feature_matrix(dates: pd.Series) -> np.ndarray:
    """(n, 2) float32 matrix of dow sin/cos for LSTM exogenous channels."""
    dt = pd.to_datetime(dates, errors="coerce")
    dow = dt.dt.dayofweek.fillna(0).to_numpy(dtype="float32")
    radians = 2.0 * np.pi * dow / 7.0
    return np.column_stack([np.sin(radians), np.cos(radians)]).astype("float32")


def rfm(
    df: pd.DataFrame,
    entity_col: str,
    date_col: str,
    amount_col: str,
    asof: pd.Timestamp | None = None,
) -> pd.DataFrame:
    """Recency / Frequency / Monetary aggregation per entity (customer)."""
    d = df.copy()
    d[date_col] = pd.to_datetime(d[date_col], errors="coerce")
    asof = asof or d[date_col].max()
    grp = d.groupby(entity_col)
    out = grp.agg(
        frequency=(date_col, "count"),
        monetary=(amount_col, "sum"),
        avg_order_value=(amount_col, "mean"),
        last_purchase=(date_col, "max"),
        first_purchase=(date_col, "min"),
    )
    out["recency_days"] = (asof - out["last_purchase"]).dt.days.astype("float32")
    out["tenure_days"] = (out["last_purchase"] - out["first_purchase"]).dt.days.astype("float32")
    out = out.drop(columns=["last_purchase", "first_purchase"]).reset_index()
    return out


def make_supervised_windows(
    values: np.ndarray, lookback: int, horizon: int
) -> tuple[np.ndarray, np.ndarray]:
    """Turn a 1-D series into (X[lookback], y[horizon]) sliding windows."""
    xs, ys = [], []
    n = len(values)
    for start in range(0, n - lookback - horizon + 1):
        xs.append(values[start : start + lookback])
        ys.append(values[start + lookback : start + lookback + horizon])
    if not xs:
        return np.empty((0, lookback)), np.empty((0, horizon))
    return np.asarray(xs, dtype="float32"), np.asarray(ys, dtype="float32")


def make_supervised_windows_multi(
    features: np.ndarray,
    target: np.ndarray,
    lookback: int,
    horizon: int,
) -> tuple[np.ndarray, np.ndarray]:
    """Multivariate windows: X ``(n, lookback, n_features)``, y ``(n, horizon)``.

    ``features`` is ``(T, n_features)``; ``target`` is the 1-D series to forecast
    (typically the scaled primary value channel).
    """
    feats = np.asarray(features, dtype="float32")
    tgt = np.asarray(target, dtype="float32").ravel()
    if feats.ndim == 1:
        feats = feats[:, None]
    n = min(len(feats), len(tgt))
    feats, tgt = feats[:n], tgt[:n]
    n_features = feats.shape[1]
    xs, ys = [], []
    for start in range(0, n - lookback - horizon + 1):
        xs.append(feats[start : start + lookback])
        ys.append(tgt[start + lookback : start + lookback + horizon])
    if not xs:
        return np.empty((0, lookback, n_features), dtype="float32"), np.empty(
            (0, horizon), dtype="float32"
        )
    return np.asarray(xs, dtype="float32"), np.asarray(ys, dtype="float32")


def coerce_numeric(df: pd.DataFrame, cols: list[str], fill: float = 0.0) -> pd.DataFrame:
    out = df.copy()
    for c in cols:
        out[c] = pd.to_numeric(out[c], errors="coerce").fillna(fill).astype("float32")
    return out


def coerce_categorical(df: pd.DataFrame, cols: list[str], fill: str = "__na__") -> pd.DataFrame:
    out = df.copy()
    for c in cols:
        out[c] = out[c].astype("string").fillna(fill).astype(str)
    return out
