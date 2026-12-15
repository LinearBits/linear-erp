"""Synthetic data generation from a FeatureSpec.

Used as a fallback so any task can train / score end-to-end without the ERP
database (``LINEAR_ML_USE_SYNTHETIC=true``). The generated data is random but
shaped exactly like the real feature spec, which is enough to exercise the full
train -> register -> predict -> write-back pipeline and the test suite.
"""

from __future__ import annotations

import numpy as np
import pandas as pd

from linearml_erp.core.features.spec import FeatureSpec


def synthesize(
    spec: FeatureSpec,
    n_rows: int = 2000,
    kind: str = "binary",
    seed: int = 42,
) -> pd.DataFrame:
    """Build a random DataFrame matching ``spec``.

    ``kind`` controls the label column: ``binary`` | ``multiclass`` |
    ``regression`` | ``none``.
    """
    rng = np.random.default_rng(seed)
    n = n_rows
    data: dict[str, np.ndarray] = {}

    # id columns
    for col in spec.id_cols:
        if col in ("tenant_id", "company_id"):
            data[col] = np.array([f"{col}-synthetic"] * n)
        else:
            data[col] = np.array([f"{col}-{i}" for i in range(n)])

    # numeric features: mix of scales
    numeric_matrix = rng.normal(size=(n, max(len(spec.numeric), 1)))
    for j, col in enumerate(spec.numeric):
        scale = 10.0 ** (j % 3)
        data[col] = numeric_matrix[:, j] * scale + scale

    # categorical features
    for col in spec.categorical:
        card = max(2, spec.cardinality.get(col, 6))
        cats = [f"{col}_{k}" for k in range(card)]
        data[col] = rng.choice(cats, size=n)

    # text features
    _WORDS = [
        "invoice",
        "refund",
        "urgent",
        "delivery",
        "product",
        "return",
        "payment",
        "late",
        "broken",
        "great",
        "slow",
        "missing",
        "thanks",
    ]
    for col in spec.text:
        data[col] = np.array(
            [" ".join(rng.choice(_WORDS, size=rng.integers(3, 10))) for _ in range(n)]
        )

    df = pd.DataFrame(data)

    # label
    if spec.label and kind != "none":
        signal = numeric_matrix[:, 0]
        if kind == "binary":
            prob = 1.0 / (1.0 + np.exp(-signal))
            df[spec.label] = (rng.uniform(size=n) < prob).astype(int)
        elif kind == "multiclass":
            classes = spec.cardinality.get(spec.label, 3)
            df[spec.label] = rng.integers(0, classes, size=n)
        elif kind == "regression":
            df[spec.label] = signal * 5.0 + rng.normal(scale=1.0, size=n) + 50.0
    return df


def synthesize_timeseries(
    n_series: int = 30,
    length: int = 180,
    seed: int = 42,
    id_col: str = "series_id",
    date_col: str = "ds",
    value_col: str = "y",
) -> pd.DataFrame:
    """Panel of daily time-series (trend + weekly seasonality + noise)."""
    rng = np.random.default_rng(seed)
    dates = pd.date_range("2024-01-01", periods=length, freq="D")
    frames = []
    for s in range(n_series):
        base = rng.uniform(20, 200)
        trend = np.linspace(0, rng.uniform(-20, 40), length)
        weekly = 10 * np.sin(2 * np.pi * (np.arange(length) % 7) / 7)
        noise = rng.normal(scale=5, size=length)
        y = np.clip(base + trend + weekly + noise, 0, None)
        frames.append(pd.DataFrame({id_col: f"series-{s}", date_col: dates, value_col: y}))
    return pd.concat(frames, ignore_index=True)


def synthesize_interactions(
    n_users: int = 400,
    n_items: int = 200,
    n_events: int = 8000,
    seed: int = 42,
    user_col: str = "user_id",
    item_col: str = "item_id",
) -> pd.DataFrame:
    """User-item interaction log for recommenders."""
    rng = np.random.default_rng(seed)
    users = rng.integers(0, n_users, size=n_events)
    # popularity-biased items
    weights = 1.0 / (1.0 + np.arange(n_items))
    weights /= weights.sum()
    items = rng.choice(n_items, size=n_events, p=weights)
    return pd.DataFrame(
        {
            user_col: [f"user-{u}" for u in users],
            item_col: [f"item-{i}" for i in items],
            "qty": rng.integers(1, 5, size=n_events),
        }
    )
