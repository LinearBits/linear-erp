"""Synthetic data generation and feature spec behaviour."""

from __future__ import annotations

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.features.synthetic import (
    synthesize,
    synthesize_interactions,
    synthesize_timeseries,
)

SPEC = FeatureSpec(
    id_cols=["entity_id"],
    numeric=["a", "b"],
    categorical=["c"],
    text=["t"],
    label="y",
    cardinality={"c": 4, "y": 3},
)


def test_synthesize_binary() -> None:
    df = synthesize(SPEC, n_rows=200, kind="binary", seed=1)
    assert len(df) == 200
    assert set(df["y"].unique()) <= {0, 1}
    assert {"entity_id", "a", "b", "c", "t", "y"} <= set(df.columns)


def test_synthesize_regression_and_multiclass() -> None:
    reg = synthesize(SPEC, n_rows=100, kind="regression", seed=2)
    assert reg["y"].dtype.kind == "f"
    multi = synthesize(SPEC, n_rows=100, kind="multiclass", seed=3)
    assert multi["y"].max() < 3


def test_synthesize_none_has_no_label() -> None:
    df = synthesize(SPEC, n_rows=50, kind="none")
    assert "y" not in df.columns


def test_timeseries_and_interactions() -> None:
    ts = synthesize_timeseries(n_series=5, length=30)
    assert {"series_id", "ds", "y"} <= set(ts.columns)
    assert ts["series_id"].nunique() == 5
    inter = synthesize_interactions(n_users=20, n_items=10, n_events=100)
    assert {"user_id", "item_id"} <= set(inter.columns)


def test_required_columns_dedupes() -> None:
    cols = SPEC.required_columns()
    assert len(cols) == len(set(cols))
