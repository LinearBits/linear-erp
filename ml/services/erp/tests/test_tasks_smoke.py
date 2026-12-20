"""End-to-end train+score smoke tests (skipped if TensorFlow isn't installed)."""

from __future__ import annotations

import pytest

pytest.importorskip("tensorflow")

from linearml_erp.core.registry_tasks import get_task


@pytest.mark.parametrize(
    "name",
    [
        "customer.churn",  # tabular binary
        "customer.ltv",  # tabular regression
        "anomaly.pos_fraud",  # autoencoder
        "recommendations.market_basket",  # retrieval (popularity fallback)
    ],
)
def test_train_and_score(name: str) -> None:
    task = get_task(name)
    # One epoch on synthetic data cannot meet the quality gates (test_promotion.py).
    result = task.run_training(
        epochs=1,
        promote_synthetic=True,
        promote_scaffold=True,
        acceptance_min_metrics={},
        acceptance_max_metrics={},
        promotion_require_acceptance=False,
        promotion_require_test=False,
        promotion_metric=None,
    )
    assert result.metrics
    assert result.promoted, result.promotion["reasons"]
    preds = get_task(name).run_scoring(write=False)
    assert len(preds.frame) > 0
    assert preds.value_col in preds.frame.columns
