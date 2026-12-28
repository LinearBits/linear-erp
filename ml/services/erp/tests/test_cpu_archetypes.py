from __future__ import annotations

import numpy as np
import pandas as pd
import pytest

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.core.task_types import AnomalyTask, ClusteringTask, TimeSeriesForecastTask


class _ClusterTask(ClusteringTask):
    name = "tests.cluster_cpu"
    n_clusters = 3
    spec = FeatureSpec(id_cols=["id"], numeric=["x", "y"])


class _AnomalyTask(AnomalyTask):
    name = "tests.anomaly_cpu"
    spec = FeatureSpec(id_cols=["id"], numeric=["x", "y"])


class _ForecastTask(TimeSeriesForecastTask):
    name = "tests.forecast_cpu"
    lookback = 14
    horizon = 3


def _cluster_dataset() -> Dataset:
    rng = np.random.default_rng(4)
    values = np.concatenate(
        [
            rng.normal((-4, -4), 0.3, size=(50, 2)),
            rng.normal((0, 4), 0.3, size=(50, 2)),
            rng.normal((4, -2), 0.3, size=(50, 2)),
        ]
    )
    return Dataset(
        pd.DataFrame({"id": np.arange(len(values)), "x": values[:, 0], "y": values[:, 1]}),
        _ClusterTask.spec,
    )


def _anomaly_dataset() -> Dataset:
    rng = np.random.default_rng(8)
    normal = rng.normal(0, 0.4, size=(120, 2))
    outliers = np.array([[7.0, 7.0], [-8.0, 7.0], [8.0, -9.0], [-7.0, -8.0]])
    values = np.concatenate([normal, outliers])
    return Dataset(
        pd.DataFrame({"id": np.arange(len(values)), "x": values[:, 0], "y": values[:, 1]}),
        _AnomalyTask.spec,
    )


def _forecast_dataset() -> Dataset:
    rows = []
    for series in range(3):
        for day in range(70):
            rows.append(
                {
                    "series_id": f"s{series}",
                    "ds": pd.Timestamp("2025-01-01") + pd.Timedelta(day, unit="D"),
                    "y": float(20 + series + 3 * np.sin(2 * np.pi * day / 7) + 0.05 * day),
                }
            )
    return Dataset(
        pd.DataFrame(rows),
        FeatureSpec(id_cols=["series_id"], numeric=["y"]),
        kind="timeseries",
    )


@pytest.mark.parametrize(
    "estimator",
    [
        "clustering.kmeans",
        "clustering.mini_batch_kmeans",
        "clustering.birch",
        "clustering.agglomerative",
        "clustering.gaussian_mixture",
    ],
)
def test_cpu_clustering_variants_use_held_out_rows(estimator: str) -> None:
    task = _ClusterTask()
    dataset = _cluster_dataset()
    config = TaskConfig(estimator=estimator, val_split=0.1, test_split=0.2, cpu_threads=1)
    model = task.build_model(dataset, config)
    model, metrics = task.fit(model, dataset, config)

    assert metrics["engine_sklearn"] == 1.0
    assert metrics["evaluation_test_rows"] > 0
    assert metrics["training_rows"] < len(dataset)
    assert metrics["silhouette"] > 0.7
    assert len(task.predict(model, dataset).frame) == len(dataset)


def test_cpu_clustering_roundtrip(tmp_path) -> None:
    task = _ClusterTask()
    dataset = _cluster_dataset()
    config = TaskConfig(estimator="clustering.agglomerative", test_split=0.2)
    model, _ = task.fit(task.build_model(dataset, config), dataset, config)
    before = task.predict(model, dataset).frame
    artifact = tmp_path / "cluster"
    artifact.mkdir()
    task.save_model(model, artifact)
    loaded = task.load_model(artifact)
    after = task.predict(loaded, dataset).frame
    np.testing.assert_array_equal(before["prediction"], after["prediction"])
    np.testing.assert_allclose(before["distance"], after["distance"])


@pytest.mark.parametrize(
    "estimator",
    [
        "anomaly.isolation_forest",
        "anomaly.one_class_svm",
        "anomaly.local_outlier_factor",
        "anomaly.elliptic_envelope",
    ],
)
def test_cpu_anomaly_variants_fit_threshold_on_train_only(estimator: str) -> None:
    task = _AnomalyTask()
    dataset = _anomaly_dataset()
    config = TaskConfig(
        estimator=estimator,
        val_split=0.1,
        test_split=0.2,
        cpu_threads=1,
        params={"anomaly_quantile": 0.9},
    )
    model, metrics = task.fit(task.build_model(dataset, config), dataset, config)
    predictions = task.predict(model, dataset).frame

    assert metrics["engine_sklearn"] == 1.0
    assert metrics["evaluation_test_rows"] > 0
    assert metrics["training_rows"] < len(dataset)
    assert np.isfinite(metrics["threshold"])
    train, _, _ = dataset.split(config.val_split, config.test_split, config.seed)
    train_scores = task._anomaly_scores(model, task._numeric(dataset, train))
    assert metrics["threshold"] == pytest.approx(np.quantile(train_scores, 0.9))
    assert predictions["anomaly_score"].notna().all()
    assert set(predictions["is_anomaly"]) <= {0, 1}


def test_cpu_anomaly_roundtrip_persists_threshold(tmp_path) -> None:
    task = _AnomalyTask()
    dataset = _anomaly_dataset()
    config = TaskConfig(estimator="anomaly.isolation_forest", params={"anomaly_quantile": 0.9})
    model, _ = task.fit(task.build_model(dataset, config), dataset, config)
    before = task.predict(model, dataset).frame
    artifact = tmp_path / "anomaly"
    artifact.mkdir()
    task.save_model(model, artifact)

    restored = _AnomalyTask()
    loaded = restored.load_model(artifact)
    after = restored.predict(loaded, dataset).frame
    np.testing.assert_allclose(before["anomaly_score"], after["anomaly_score"])
    np.testing.assert_array_equal(before["is_anomaly"], after["is_anomaly"])


@pytest.mark.parametrize(
    "estimator",
    [
        "forecast.seasonal_naive",
        "forecast.ridge_direct",
        "forecast.hist_gradient_boosting_direct",
    ],
)
def test_cpu_forecast_variants_preserve_temporal_holdout(estimator: str) -> None:
    task = _ForecastTask()
    dataset = _forecast_dataset()
    params = {"seasonal_period": 7}
    if estimator.endswith("hist_gradient_boosting_direct"):
        params["estimator_params"] = {"max_iter": 20}
    config = TaskConfig(estimator=estimator, val_split=0.2, cpu_threads=1, params=params)
    model, metrics = task.fit(task.build_model(dataset, config), dataset, config)

    assert metrics["engine_classical"] == 1.0
    assert metrics["training_windows"] > 0
    assert metrics["evaluation_validation_windows"] > 0
    predictions = task.predict(model, dataset).frame
    assert len(predictions) == 3
    assert predictions["prediction"].ge(0).all()


def test_cpu_direct_forecast_roundtrip(tmp_path) -> None:
    task = _ForecastTask()
    dataset = _forecast_dataset()
    config = TaskConfig(estimator="forecast.ridge_direct", val_split=0.2)
    model, _ = task.fit(task.build_model(dataset, config), dataset, config)
    before = task.predict(model, dataset).frame
    artifact = tmp_path / "forecast"
    artifact.mkdir()
    task.save_model(model, artifact)

    restored = _ForecastTask()
    loaded = restored.load_model(artifact)
    after = restored.predict(loaded, dataset).frame
    np.testing.assert_allclose(before["prediction"], after["prediction"])
    assert before["forecast"].tolist() == after["forecast"].tolist()


def test_forecast_rejects_non_forecasting_estimator() -> None:
    with pytest.raises(ValueError, match="unsupported CPU forecast estimator"):
        _ForecastTask().build_model(
            _forecast_dataset(), TaskConfig(estimator="classification.logistic_regression")
        )


def test_cpu_forecast_predict_invokes_model_once_and_matches_single_series() -> None:
    task = _ForecastTask()
    dataset = _forecast_dataset()
    config = TaskConfig(estimator="forecast.ridge_direct", val_split=0.2)
    model, _ = task.fit(task.build_model(dataset, config), dataset, config)

    calls = 0
    orig_predict = model.predict

    def counting_predict(x):
        nonlocal calls
        calls += 1
        return orig_predict(x)

    model.predict = counting_predict  # type: ignore[method-assign]
    batched = task.predict(model, dataset).frame
    assert calls == 1

    model.predict = orig_predict  # type: ignore[method-assign]
    for sid in ["s0", "s1", "s2"]:
        single_ds = Dataset(
            dataset.frame[dataset.frame["series_id"] == sid].copy(),
            dataset.spec,
            kind="timeseries",
        )
        single_row = task.predict(model, single_ds).frame.iloc[0]
        batch_row = batched[batched["series_id"] == sid].iloc[0]
        np.testing.assert_allclose(batch_row["prediction"], single_row["prediction"], rtol=1e-6)
        assert batch_row["forecast"] == single_row["forecast"]
        assert batch_row["forecast_start"] == single_row["forecast_start"]
