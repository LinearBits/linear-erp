"""Optuna HPO for mature/tabular ERP tasks.

Each trial overrides ``epochs``, ``learning_rate``, and ``batch_size``, then
runs a full ``run_training``. Best params are logged to MLflow.
"""

from __future__ import annotations

import math
from typing import Any

from linearml_core import hpo as core_hpo

from linearml_erp.core.maturity import HPO_TASKS
from linearml_erp.core.registry_tasks import get_task
from linearml_erp.core.tenancy import TenantCtx


def suggest_overrides(trial: Any) -> dict[str, Any]:
    return {
        "epochs": trial.suggest_int("epochs", 3, 20),
        "learning_rate": trial.suggest_float("learning_rate", 1e-4, 1e-2, log=True),
        "batch_size": trial.suggest_categorical("batch_size", [64, 128, 256, 512]),
    }


def objective_value(metrics: dict[str, Any]) -> float:
    for key in ("roc_auc", "auc", "f1_macro", "f1", "accuracy", "r2", "val_accuracy"):
        if metrics.get(key) is not None:
            value = float(metrics[key])
            if math.isfinite(value):
                return value
    for key in ("mae", "mse", "rmse", "val_loss", "loss"):
        if metrics.get(key) is not None:
            value = float(metrics[key])
            if math.isfinite(value):
                return -value
    raise ValueError("HPO trial produced no finite optimization metric")


def run_hpo(
    task_name: str,
    *,
    tenant: str | None = None,
    company: str | None = None,
    n_trials: int = 8,
    storage: str | None = None,
    final_test_split: float = 0.1,
) -> dict[str, Any]:
    if task_name not in HPO_TASKS:
        raise ValueError(f"HPO not supported for '{task_name}'. Supported: {', '.join(HPO_TASKS)}")

    if int(n_trials) < 1:
        raise ValueError("n_trials must be at least 1")
    if not math.isfinite(final_test_split) or not 0.0 < final_test_split < 1.0:
        raise ValueError("final_test_split must be between 0 and 1")
    ctx = TenantCtx.resolve(tenant, company)
    task = get_task(task_name)
    scope = ctx.artifact_scope or "global"
    study = core_hpo.create_study(
        study_name=f"erp-{task_name}-{scope}",
        direction="maximize",
        storage=storage,
        load_if_exists=True,
    )

    def objective(trial: Any) -> float:
        result = task.run_training(
            ctx,
            promote=False,
            test_split=0.0,
            **suggest_overrides(trial),
        )
        return objective_value(dict(result.metrics or {}))

    study.optimize(objective, n_trials=int(n_trials))
    best = dict(study.best_params)
    final = task.run_training(
        ctx,
        promote=True,
        test_split=float(final_test_split),
        promotion_require_acceptance=True,
        promotion_require_test=True,
        **best,
    )
    mlflow_run_id = core_hpo.log_study_best_to_mlflow(
        study,
        run_name=f"erp-{task_name}-hpo-best",
        tags={"service": "erp", "task": task_name, "artifact_scope": scope},
    )
    return {
        "task": task_name,
        "metrics": dict(final.metrics or {}),
        "promoted": final.promoted,
        "promotion": dict(final.promotion or {}),
        "hpo": {
            "n_trials": int(n_trials),
            "best_value": float(study.best_value) if study.best_value is not None else None,
            "best_params": best,
            "mlflow_run_id": mlflow_run_id,
            "final_test_split": float(final_test_split),
        },
    }
