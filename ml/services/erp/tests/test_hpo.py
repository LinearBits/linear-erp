from __future__ import annotations

from typing import Any, ClassVar

import pytest

from linearml_erp import hpo
from linearml_erp.core.schemas import TrainResult
from linearml_erp.core.tenancy import TenantCtx


class _Trial:
    def suggest_int(self, _name: str, low: int, _high: int) -> int:
        return low

    def suggest_float(self, _name: str, low: float, _high: float, **_kwargs: Any) -> float:
        return low

    def suggest_categorical(self, _name: str, choices: list[int]) -> int:
        return choices[0]


class _Study:
    best_params: ClassVar[dict[str, Any]] = {
        "epochs": 3,
        "learning_rate": 1e-4,
        "batch_size": 64,
    }
    best_value = 0.8

    def optimize(self, objective: Any, n_trials: int) -> None:
        assert n_trials == 1
        assert objective(_Trial()) == 0.8


def test_hpo_trials_use_validation_and_cannot_promote(monkeypatch: pytest.MonkeyPatch) -> None:
    calls: list[dict[str, Any]] = []

    class _Task:
        def run_training(self, _ctx: TenantCtx, **kwargs: Any) -> TrainResult:
            calls.append(kwargs)
            final = kwargs.get("test_split") != 0.0
            return TrainResult(
                task="customer.churn",
                metrics={
                    "roc_auc": 0.8,
                    "evaluation_test_rows": 2.0 if final else 0.0,
                },
                run_id=None,
                model_uri="model",
                params={},
                n_rows=10,
                promoted=final,
                promotion={"eligible": final, "reasons": ()},
            )

    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")
    monkeypatch.setattr(hpo.TenantCtx, "resolve", lambda *_args: ctx)
    monkeypatch.setattr(hpo, "get_task", lambda _name: _Task())
    monkeypatch.setattr(hpo.core_hpo, "create_study", lambda **_kwargs: _Study())
    monkeypatch.setattr(hpo.core_hpo, "log_study_best_to_mlflow", lambda *_a, **_k: None)

    result = hpo.run_hpo("customer.churn", n_trials=1)

    assert calls[0]["promote"] is False
    assert calls[0]["test_split"] == 0.0
    assert calls[1]["promote"] is True
    assert calls[1]["test_split"] == 0.1
    assert calls[1]["promotion_require_acceptance"] is True
    assert calls[1]["promotion_require_test"] is True
    assert result["promoted"] is True
    assert result["hpo"]["final_test_split"] == 0.1
    assert result["hpo"]["best_value"] == 0.8


def test_objective_value_rejects_missing_or_nonfinite_metrics() -> None:
    assert hpo.objective_value({"auc": 0.91, "accuracy": 0.8}) == 0.91
    with pytest.raises(ValueError, match="finite"):
        hpo.objective_value({"roc_auc": float("nan")})
    with pytest.raises(ValueError, match="finite"):
        hpo.objective_value({})


def test_hpo_rejects_empty_search() -> None:
    with pytest.raises(ValueError, match="at least 1"):
        hpo.run_hpo("customer.churn", n_trials=0)


@pytest.mark.parametrize("value", [0.0, 1.0, float("nan")])
def test_hpo_rejects_invalid_final_test_split(value: float) -> None:
    with pytest.raises(ValueError, match="final_test_split"):
        hpo.run_hpo("customer.churn", n_trials=1, final_test_split=value)
