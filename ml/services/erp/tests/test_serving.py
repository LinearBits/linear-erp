"""Predictor cache + online record scoring (skipped without TensorFlow)."""

from __future__ import annotations

import pytest

pytest.importorskip("tensorflow")

from linearml_erp.core.features.synthetic import synthesize
from linearml_erp.core.registry_tasks import get_task
from linearml_erp.core.serving import Predictor


def test_predict_uses_warm_cache() -> None:
    get_task("customer.churn").run_training(epochs=1, promote_synthetic=True)
    p = Predictor()
    rows = p.predict("customer.churn", limit=5)
    assert 0 < len(rows) <= 5
    # repeated loads reuse the same warm model instance (same on-disk version)
    assert p._load("customer.churn") is p._load("customer.churn")


def test_predict_records_online() -> None:
    task = get_task("customer.churn")
    task.run_training(epochs=1, promote_synthetic=True)
    frame = synthesize(task.spec, n_rows=4, kind="binary")
    out = Predictor().predict_records("customer.churn", frame.to_dict(orient="records"))
    assert len(out) == 4
    assert "prediction" in out[0]


def test_predict_records_empty_is_noop() -> None:
    assert Predictor().predict_records("customer.churn", []) == []


def test_invalidate_clears_cache() -> None:
    get_task("customer.churn").run_training(epochs=1, promote_synthetic=True)
    p = Predictor()
    p.predict("customer.churn", limit=1)
    assert ("customer.churn", None) in p._cache
    p.invalidate("customer.churn")
    assert not any(key[0] == "customer.churn" for key in p._cache)
