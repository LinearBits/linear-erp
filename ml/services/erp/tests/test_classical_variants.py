from __future__ import annotations

import numpy as np
import pandas as pd
import pytest

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask


class _BinaryTask(TabularSupervisedTask):
    name = "tests.binary"
    objective = "binary"
    spec = FeatureSpec(
        id_cols=["id"],
        numeric=["amount", "age"],
        categorical=["channel"],
        label="label",
        date_col="event_at",
    )


class _RegressionTask(_BinaryTask):
    name = "tests.regression"
    objective = "regression"


def _dataset(*, regression: bool = False) -> Dataset:
    rng = np.random.default_rng(7)
    n = 320
    amount = rng.normal(size=n)
    age = rng.normal(40, 10, size=n)
    channel = np.where(np.arange(n) % 3 == 0, "store", "web")
    if regression:
        label = 4.0 * amount + 0.1 * age + (channel == "web") + rng.normal(0, 0.1, n)
    else:
        label = (amount + 0.03 * age + (channel == "web") > 1.1).astype(int)
    frame = pd.DataFrame(
        {
            "id": [f"row-{index}" for index in range(n)],
            "event_at": pd.date_range("2025-01-01", periods=n, freq="D", tz="UTC"),
            "amount": amount,
            "age": age,
            "channel": channel,
            "label": label,
        }
    )
    spec = _RegressionTask.spec if regression else _BinaryTask.spec
    return Dataset(frame=frame, spec=spec, kind="tabular")


def test_classical_binary_variant_trains_predicts_and_roundtrips(tmp_path) -> None:
    task = _BinaryTask()
    dataset = _dataset()
    config = TaskConfig(
        estimator="classification.logistic_regression",
        cpu_threads=1,
        val_split=0.2,
        test_split=0.2,
        max_rows=180,
    )
    model = task.build_model(dataset, config)
    model, metrics = task.fit(model, dataset, config)
    assert metrics["engine_sklearn"] == 1.0
    assert metrics["auc"] > 0.95

    predictions = task.predict(model, dataset)
    assert predictions.frame["score"].between(0, 1).all()
    assert set(predictions.frame["prediction"]) <= {0, 1}

    artifact = tmp_path / "model"
    artifact.mkdir()
    task.save_model(model, artifact)
    assert (artifact / "model.joblib").is_file()
    assert (artifact / "model-engine.json").is_file()
    loaded = task.load_model(artifact)
    loaded_predictions = task.predict(loaded, dataset)
    np.testing.assert_allclose(
        predictions.frame["score"], loaded_predictions.frame["score"], rtol=1e-7
    )


def test_classical_regression_variant_and_training_row_budget() -> None:
    task = _RegressionTask()
    dataset = _dataset(regression=True)
    config = TaskConfig(
        estimator="regression.hist_gradient_boosting",
        cpu_threads=1,
        val_split=0.2,
        test_split=0.2,
        max_rows=100,
    )
    train, validation, test = task._split(dataset, config)
    assert len(train) == 100
    assert len(validation) > 0 and len(test) > 0

    model = task.build_model(dataset, config)
    model, metrics = task.fit(model, dataset, config)
    assert metrics["engine_sklearn"] == 1.0
    assert metrics["rmse"] < 1.5
    assert len(task.predict(model, dataset).frame) == len(dataset)


def test_classical_variant_rejects_wrong_problem_family() -> None:
    task = _BinaryTask()
    with pytest.raises(ValueError, match="expected classification"):
        task.build_model(
            _dataset(),
            TaskConfig(estimator="regression.ridge", cpu_threads=1),
        )


def test_classical_variant_rejects_text_without_task_owned_transformer() -> None:
    task = _BinaryTask()
    dataset = _dataset()
    dataset.spec = FeatureSpec(text=["channel"], label="label")
    with pytest.raises(ValueError, match="do not consume text"):
        task._classical_features(dataset.frame, dataset)


def test_auto_classical_selection_uses_validation_then_scores_test(tmp_path) -> None:
    task = _BinaryTask()
    dataset = _dataset()
    config = TaskConfig(
        estimator="auto",
        cpu_threads=1,
        val_split=0.2,
        test_split=0.2,
        params={
            "auto_models": [
                "classification.logistic_regression",
                "classification.gaussian_naive_bayes",
                "classification.sgd_log_loss",
            ],
            "auto_budget_seconds": 20,
        },
    )

    candidate = task.build_model(dataset, config)
    model, metrics = task.fit(candidate, dataset, config)

    assert model._linearml_engine == "sklearn"
    assert model._linearml_model_spec["name"] in config.params["auto_models"]
    assert model._linearml_model_spec["selection_metric"] == "roc_auc"
    assert metrics["selection_candidates"] == 3.0
    assert metrics["selection_succeeded"] == 3.0
    assert metrics["auc"] > 0.9

    artifact = tmp_path / "auto-model"
    artifact.mkdir()
    task.save_model(model, artifact)
    loaded = task.load_model(artifact)
    assert loaded._linearml_engine == "sklearn"
    assert loaded._linearml_model_spec["name"] == model._linearml_model_spec["name"]


def test_auto_classical_selection_rejects_unbounded_budget() -> None:
    task = _BinaryTask()
    dataset = _dataset()
    config = TaskConfig(
        estimator="auto",
        params={"auto_budget_seconds": float("inf")},
    )
    with pytest.raises(ValueError, match="positive finite"):
        task.fit(task.build_model(dataset, config), dataset, config)
