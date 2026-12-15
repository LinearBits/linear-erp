"""Fail-closed acceptance and incumbent gates for ERP model promotion."""

from __future__ import annotations

import math
from collections.abc import Mapping
from dataclasses import asdict, dataclass
from typing import Any

from linearml_erp.core.schemas import TaskConfig


@dataclass(frozen=True)
class PromotionDecision:
    eligible: bool
    reasons: tuple[str, ...]
    candidate_metric: float | None
    incumbent_metric: float | None

    def metadata(self) -> dict[str, Any]:
        return asdict(self)


def _finite_metric(metrics: Mapping[str, Any], name: str) -> float | None:
    raw = metrics.get(name)
    if isinstance(raw, bool):
        return float(raw)
    if not isinstance(raw, (int, float)):
        return None
    value = float(raw)
    return value if math.isfinite(value) else None


def evaluate_promotion(
    metrics: Mapping[str, Any],
    cfg: TaskConfig,
    *,
    incumbent_metadata: Mapping[str, Any] | None = None,
) -> PromotionDecision:
    """Evaluate absolute thresholds, test evidence and incumbent regression."""
    reasons: list[str] = []
    minimums = cfg.acceptance_min_metrics
    maximums = cfg.acceptance_max_metrics

    if cfg.promotion_require_acceptance and not minimums and not maximums:
        reasons.append("acceptance thresholds are required but not configured")

    if cfg.promotion_require_test:
        test_rows = _finite_metric(metrics, "evaluation_test_rows")
        if test_rows is None or test_rows < 1:
            reasons.append("an untouched test evaluation is required")

    for name, threshold in minimums.items():
        value = _finite_metric(metrics, name)
        if value is None:
            reasons.append(f"required metric '{name}' is missing or non-finite")
        elif value < threshold:
            reasons.append(f"{name}={value:.6g} is below minimum {threshold:.6g}")

    for name, threshold in maximums.items():
        value = _finite_metric(metrics, name)
        if value is None:
            reasons.append(f"required metric '{name}' is missing or non-finite")
        elif value > threshold:
            reasons.append(f"{name}={value:.6g} exceeds maximum {threshold:.6g}")

    metric_name = cfg.promotion_metric
    candidate_metric = _finite_metric(metrics, metric_name) if metric_name else None
    incumbent_metric: float | None = None
    if metric_name:
        if candidate_metric is None:
            reasons.append(f"promotion metric '{metric_name}' is missing or non-finite")
        if incumbent_metadata is not None:
            incumbent_metrics = incumbent_metadata.get("metrics")
            if not isinstance(incumbent_metrics, Mapping):
                reasons.append("incumbent metrics are missing")
            else:
                incumbent_metric = _finite_metric(incumbent_metrics, metric_name)
                if incumbent_metric is None:
                    reasons.append(f"incumbent metric '{metric_name}' is missing or non-finite")
                elif candidate_metric is not None:
                    delta = cfg.promotion_min_delta
                    if cfg.promotion_direction == "maximize":
                        required = incumbent_metric + delta
                        if candidate_metric < required:
                            reasons.append(
                                f"{metric_name}={candidate_metric:.6g} does not meet incumbent "
                                f"gate {required:.6g}"
                            )
                    else:
                        required = incumbent_metric - delta
                        if candidate_metric > required:
                            reasons.append(
                                f"{metric_name}={candidate_metric:.6g} does not meet incumbent "
                                f"gate {required:.6g}"
                            )

    return PromotionDecision(
        eligible=not reasons,
        reasons=tuple(reasons),
        candidate_metric=candidate_metric,
        incumbent_metric=incumbent_metric,
    )
