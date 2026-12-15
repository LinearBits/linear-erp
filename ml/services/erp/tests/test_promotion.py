from __future__ import annotations

import pytest
from pydantic import ValidationError

from linearml_erp.core.promotion import evaluate_promotion
from linearml_erp.core.schemas import TaskConfig


def _config(**overrides: object) -> TaskConfig:
    return TaskConfig(
        acceptance_min_metrics={"auc": 0.6},
        promotion_metric="auc",
        promotion_direction="maximize",
        promotion_require_acceptance=True,
        promotion_require_test=True,
        **overrides,
    )


def test_candidate_must_pass_threshold_test_and_incumbent() -> None:
    cfg = _config(promotion_min_delta=0.01)
    incumbent = {"metrics": {"auc": 0.7}}

    accepted = evaluate_promotion(
        {"auc": 0.72, "evaluation_test_rows": 100.0},
        cfg,
        incumbent_metadata=incumbent,
    )
    regressed = evaluate_promotion(
        {"auc": 0.70, "evaluation_test_rows": 100.0},
        cfg,
        incumbent_metadata=incumbent,
    )

    assert accepted.eligible is True
    assert accepted.candidate_metric == 0.72
    assert accepted.incumbent_metric == 0.7
    assert regressed.eligible is False
    assert any("incumbent gate" in reason for reason in regressed.reasons)


def test_missing_test_or_metric_fails_closed() -> None:
    decision = evaluate_promotion({"auc": float("nan")}, _config())

    assert decision.eligible is False
    assert any("test evaluation" in reason for reason in decision.reasons)
    assert any("non-finite" in reason for reason in decision.reasons)


def test_maximum_metric_supports_loss_gates() -> None:
    cfg = TaskConfig(
        acceptance_max_metrics={"mae": 5.0},
        promotion_metric="mae",
        promotion_direction="minimize",
        promotion_require_acceptance=True,
    )

    assert evaluate_promotion({"mae": 4.9}, cfg).eligible is True
    assert evaluate_promotion({"mae": 5.1}, cfg).eligible is False


def test_invalid_overlapping_thresholds_are_rejected() -> None:
    with pytest.raises(ValidationError, match="both minimum and maximum"):
        TaskConfig(
            acceptance_min_metrics={"auc": 0.6},
            acceptance_max_metrics={"auc": 0.9},
        )
