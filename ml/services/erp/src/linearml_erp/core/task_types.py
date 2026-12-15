"""Task-type base classes (model archetypes).

Each archetype implements the ``BaseTask`` modelling hooks generically for a
family of models. Concrete tasks subclass one of these and only implement
``prepare_data`` (their SQL + feature spec). Supported archetypes:

- ``TabularSupervisedTask``   classification / regression (DNN feature columns)
- ``AnomalyTask``             autoencoder reconstruction-error detection
- ``TimeSeriesForecastTask``  LSTM sequence forecasting
- ``TextClassifierTask``      text classification
- ``TextEmbeddingTask``       text -> embedding vectors (for pgvector search)
- ``ClusteringTask``          autoencoder + KMeans segmentation
- ``RetrievalTask``           TFRS two-tower (popularity fallback)
- ``VisionClassifierTask``    MobileNetV2 transfer learning
"""

from __future__ import annotations

import json
import math
from pathlib import Path
from types import SimpleNamespace
from typing import Any, ClassVar

import numpy as np
import pandas as pd
from sklearn.base import BaseEstimator, ClusterMixin

from linearml_erp.core import evaluation, vision_files
from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.data_access import (
    load_interactions_or_synthesize,
    load_or_synthesize,
    load_timeseries_or_synthesize,
    mark_data_source,
)
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx


def _save_keras(model: Any, path: Path) -> None:
    model.save(path / "model.keras")


def _load_keras(path: Path) -> Any:
    import tensorflow as tf

    return tf.keras.models.load_model(path / "model.keras")


def _ids_frame(ds: Dataset) -> pd.DataFrame:
    if ds.spec.id_cols:
        return ds.frame[ds.spec.id_cols].reset_index(drop=True).copy()
    return pd.DataFrame(index=range(len(ds.frame))).reset_index(drop=True)


def _estimator_params(cfg: TaskConfig) -> dict[str, Any]:
    params = cfg.params.get("estimator_params", {})
    if not isinstance(params, dict):
        raise ValueError("estimator_params must be an object")
    return dict(params)


def _unsupervised_split(
    ds: Dataset, cfg: TaskConfig
) -> tuple[pd.DataFrame, pd.DataFrame, pd.DataFrame]:
    train, validation, test = ds.split(cfg.val_split, cfg.test_split, cfg.seed)
    if cfg.max_rows is not None:
        if cfg.max_rows < 1:
            raise ValueError("max_rows must be positive")
        train = train.tail(cfg.max_rows).copy()
    if train.empty:
        raise ValueError("unsupervised training split is empty")
    return train, validation, test


class _InductiveAgglomerative(ClusterMixin, BaseEstimator):
    """Add nearest-centroid inference to sklearn's fit-only clustering model."""

    def __init__(self, estimator: Any) -> None:
        self.estimator = estimator

    def fit(self, values: np.ndarray, targets: np.ndarray | None = None) -> _InductiveAgglomerative:
        del targets
        labels = np.asarray(self.estimator.fit_predict(values), dtype=int)
        self.labels_ = labels
        self.cluster_labels_ = np.unique(labels)
        self.cluster_centers_ = np.stack(
            [values[labels == label].mean(axis=0) for label in self.cluster_labels_]
        )
        return self

    def transform(self, values: np.ndarray) -> np.ndarray:
        return np.linalg.norm(values[:, None, :] - self.cluster_centers_[None, :, :], axis=2)

    def predict(self, values: np.ndarray) -> np.ndarray:
        nearest = np.argmin(self.transform(values), axis=1)
        return self.cluster_labels_[nearest]


class _SeasonalNaiveForecaster:
    def __init__(self, *, horizon: int, period: int) -> None:
        self.horizon = horizon
        self.period = period
        self._linearml_engine = "classical-forecast-seasonal"
        self._linearml_model_spec = {
            "name": "forecast.seasonal_naive",
            "problem_type": "forecasting",
            "family": "seasonal-naive",
            "license_spdx": "bsd-3-clause",
            "cost_tier": "tiny",
        }

    def fit(self, values: np.ndarray, targets: np.ndarray) -> _SeasonalNaiveForecaster:
        return self

    def predict(self, values: np.ndarray, verbose: int = 0) -> np.ndarray:
        del verbose
        history = np.asarray(values)[:, :, 0]
        period = max(1, min(self.period, history.shape[1]))
        pattern = history[:, -period:]
        return pattern[:, np.arange(self.horizon) % period]


# --------------------------------------------------------------------------- #
# Tabular supervised
# --------------------------------------------------------------------------- #
class TabularSupervisedTask(BaseTask):
    objective: ClassVar[str] = "binary"  # binary | multiclass | regression
    num_classes: ClassVar[int] = 2
    sql: ClassVar[str] = ""
    spec: ClassVar[FeatureSpec] = FeatureSpec()
    synth_rows: ClassVar[int] = 3000

    def _synth_kind(self) -> str:
        return {"regression": "regression", "multiclass": "multiclass"}.get(
            self.objective, "binary"
        )

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        frame = load_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            spec=self.spec,
            kind=self._synth_kind(),
            n_rows=self.synth_rows,
            seed=self.default_config.seed,
        )
        return Dataset(frame=frame, spec=self.spec, kind="tabular")

    def _split(
        self, ds: Dataset, cfg: TaskConfig
    ) -> tuple[pd.DataFrame, pd.DataFrame, pd.DataFrame]:
        """Prefer chronological holdout when a date/as_of column is present."""
        train_df, validation_df, test_df = ds.split(cfg.val_split, cfg.test_split, cfg.seed)
        if cfg.max_rows is not None:
            if cfg.max_rows < 1:
                raise ValueError("max_rows must be positive")
            train_df = train_df.tail(cfg.max_rows).copy()
        return train_df, validation_df, test_df

    def _classical_features(self, frame: pd.DataFrame, ds: Dataset) -> pd.DataFrame:
        if ds.spec.text:
            raise ValueError(
                f"{self.name}: classical tabular estimators do not consume text columns; "
                "use TextClassifierTask or a task-owned text transformer"
            )
        return frame[ds.spec.all_features()].copy()

    def _build_classical_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        from linearml_core.model_zoo import build_tabular_preprocessor, default_model_zoo
        from sklearn.pipeline import make_pipeline

        assert cfg.estimator
        if cfg.estimator == "auto":
            return SimpleNamespace(_linearml_engine="sklearn-auto")
        problem_type = "regression" if self.objective == "regression" else "classification"
        zoo = default_model_zoo(seed=cfg.seed, cpu_threads=cfg.cpu_threads)
        variation = zoo.get(cfg.estimator)
        if variation.problem_type != problem_type:
            raise ValueError(
                f"{cfg.estimator} is a {variation.problem_type} model, expected {problem_type}"
            )
        preprocessor = build_tabular_preprocessor(
            numeric_columns=list(ds.spec.numeric),
            categorical_columns=list(ds.spec.categorical),
            dense=True,
            minimum_category_frequency=2,
        )
        model = make_pipeline(preprocessor, variation.build())
        model._linearml_engine = "sklearn"  # type: ignore[attr-defined]
        model._linearml_model_spec = variation.metadata()  # type: ignore[attr-defined]
        return model

    def _evaluate_classical(self, model: Any, frame: pd.DataFrame, ds: Dataset) -> dict[str, float]:
        label = ds.spec.label
        assert label, "supervised task requires a label column"
        features = self._classical_features(frame, ds)
        y_true = frame[label].to_numpy()
        if self.objective == "regression":
            return evaluation.regression_metrics(y_true, model.predict(features))
        if self.objective == "multiclass":
            return evaluation.accuracy_multiclass(y_true, model.predict(features))
        classes = list(model.classes_)
        positive_index = classes.index(1) if 1 in classes else -1
        probabilities = model.predict_proba(features)[:, positive_index]
        return evaluation.classification_metrics(y_true, probabilities)

    def _fit_auto_classical(self, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        from linearml_core.model_zoo import (
            benchmark_holdout,
            build_tabular_preprocessor,
            default_model_zoo,
        )
        from sklearn.pipeline import make_pipeline

        train_df, val_df, test_df = self._split(ds, cfg)
        if val_df.empty:
            raise ValueError("automatic model selection requires a non-empty validation split")
        label = ds.spec.label
        assert label, "supervised task requires a label column"
        problem_type = "regression" if self.objective == "regression" else "classification"
        zoo = default_model_zoo(seed=cfg.seed, cpu_threads=cfg.cpu_threads)
        requested = cfg.params.get("auto_models")
        if requested is None:
            cost_order = {"tiny": 0, "small": 1, "medium": 2}
            names = [
                spec.name
                for spec in sorted(
                    zoo.list(problem_type),
                    key=lambda spec: (cost_order[spec.cost_tier], spec.name),
                )
            ]
        elif (
            isinstance(requested, list)
            and requested
            and all(isinstance(name, str) for name in requested)
        ):
            names = requested
        else:
            raise ValueError("auto_models must be a non-empty list of model names")

        preprocessor = build_tabular_preprocessor(
            numeric_columns=list(ds.spec.numeric),
            categorical_columns=list(ds.spec.categorical),
            dense=True,
            minimum_category_frequency=2,
        )
        x_train = preprocessor.fit_transform(self._classical_features(train_df, ds))
        x_validation = preprocessor.transform(self._classical_features(val_df, ds))
        budget = float(cfg.params.get("auto_budget_seconds", 180.0))
        if not math.isfinite(budget) or budget <= 0:
            raise ValueError("auto_budget_seconds must be a positive finite number")
        report = benchmark_holdout(
            zoo,
            names,
            x_train,
            train_df[label].to_numpy(),
            x_validation,
            val_df[label].to_numpy(),
            problem_type=problem_type,
            budget_seconds=budget,
        )
        champion = report.champion
        if champion is None:
            failures = "; ".join(
                f"{record.model}: {record.error or record.status}" for record in report.records
            )
            raise RuntimeError(f"automatic model selection found no viable model: {failures}")

        selected = zoo.get(champion.model)
        final_preprocessor = build_tabular_preprocessor(
            numeric_columns=list(ds.spec.numeric),
            categorical_columns=list(ds.spec.categorical),
            dense=True,
            minimum_category_frequency=2,
        )
        model = make_pipeline(final_preprocessor, selected.build())
        fit_df = pd.concat([train_df, val_df], ignore_index=True) if len(test_df) else train_df
        model.fit(self._classical_features(fit_df, ds), fit_df[label].to_numpy())
        eval_df = test_df if len(test_df) else val_df
        metrics = self._evaluate_classical(model, eval_df, ds)
        successful = sum(record.status == "ok" for record in report.records)
        metrics.update(
            {
                "engine_sklearn": 1.0,
                "evaluation_test_rows": float(len(test_df)),
                "evaluation_validation_rows": float(len(val_df)),
                "selection_score": float(champion.score),
                "selection_candidates": float(len(report.records)),
                "selection_succeeded": float(successful),
            }
        )
        model._linearml_engine = "sklearn"  # type: ignore[attr-defined]
        model._linearml_model_spec = {  # type: ignore[attr-defined]
            **selected.metadata(),
            "selection_metric": report.metric,
            "selection_score": champion.score,
            "selection_candidates": [
                {
                    "model": record.model,
                    "status": record.status,
                    "score": record.score,
                    "train_seconds": record.train_seconds,
                    "predict_ms_per_row": record.predict_ms_per_row,
                    "error": record.error,
                }
                for record in report.records
            ],
        }
        return model, metrics

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        if cfg.estimator:
            return self._build_classical_model(ds, cfg)
        from linearml_erp.core.models import build_tabular_dnn, df_to_inputs

        train_df, _, _ = self._split(ds, cfg)
        train_inputs = df_to_inputs(train_df, ds.spec)
        return build_tabular_dnn(
            ds.spec,
            train_inputs,
            objective=self.objective,
            num_classes=self.num_classes,
            learning_rate=cfg.learning_rate,
        )

    def _metrics(self, y_true: np.ndarray, preds: np.ndarray) -> dict[str, float]:
        if self.objective == "regression":
            return evaluation.regression_metrics(y_true, preds.ravel())
        if self.objective == "multiclass":
            return evaluation.accuracy_multiclass(y_true, preds.argmax(axis=1))
        return evaluation.classification_metrics(y_true, preds.ravel())

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        if getattr(model, "_linearml_engine", None) == "sklearn-auto":
            return self._fit_auto_classical(ds, cfg)
        if getattr(model, "_linearml_engine", None) == "sklearn":
            train_df, val_df, test_df = self._split(ds, cfg)
            label = ds.spec.label
            assert label, "supervised task requires a label column"
            model.fit(self._classical_features(train_df, ds), train_df[label].to_numpy())
            eval_df = test_df if len(test_df) else val_df if len(val_df) else train_df
            metrics = self._evaluate_classical(model, eval_df, ds)
            metrics["engine_sklearn"] = 1.0
            metrics["evaluation_test_rows"] = float(len(test_df))
            metrics["evaluation_validation_rows"] = float(len(val_df))
            return model, metrics

        from linearml_erp.core.models import df_to_inputs

        train_df, val_df, test_df = self._split(ds, cfg)
        label = ds.spec.label
        assert label, "supervised task requires a label column"
        x_tr, y_tr = df_to_inputs(train_df, ds.spec), train_df[label].to_numpy()
        x_val, y_val = df_to_inputs(val_df, ds.spec), val_df[label].to_numpy()
        model.fit(
            x_tr,
            y_tr,
            validation_data=(x_val, y_val) if len(val_df) else None,
            epochs=cfg.epochs,
            batch_size=cfg.batch_size,
            verbose=0,
        )
        eval_df = test_df if len(test_df) else val_df if len(val_df) else train_df
        preds = model.predict(df_to_inputs(eval_df, ds.spec), verbose=0)
        metrics = self._metrics(eval_df[label].to_numpy(), preds)
        metrics["evaluation_test_rows"] = float(len(test_df))
        metrics["evaluation_validation_rows"] = float(len(val_df))
        return model, metrics

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        if getattr(model, "_linearml_engine", None) == "sklearn":
            features = self._classical_features(ds.frame, ds)
            out = _ids_frame(ds)
            if self.objective == "regression":
                out["prediction"] = model.predict(features)
                return Predictions(out, self.name, value_col="prediction")
            if self.objective == "multiclass":
                probabilities = model.predict_proba(features)
                out["prediction"] = model.predict(features)
                out["confidence"] = probabilities.max(axis=1)
                return Predictions(out, self.name, value_col="prediction", score_col="confidence")
            classes = list(model.classes_)
            positive_index = classes.index(1) if 1 in classes else -1
            probability = model.predict_proba(features)[:, positive_index]
            out["prediction"] = (probability >= 0.5).astype(int)
            out["score"] = probability
            return Predictions(out, self.name, value_col="prediction", score_col="score")

        from linearml_erp.core.models import df_to_inputs

        p = model.predict(df_to_inputs(ds.frame, ds.spec), verbose=0)
        out = _ids_frame(ds)
        if self.objective == "regression":
            out["prediction"] = p.ravel()
            return Predictions(out, self.name, value_col="prediction")
        if self.objective == "multiclass":
            out["prediction"] = p.argmax(axis=1)
            out["confidence"] = p.max(axis=1)
            return Predictions(out, self.name, value_col="prediction", score_col="confidence")
        prob = p.ravel()
        out["prediction"] = (prob >= 0.5).astype(int)
        out["score"] = prob
        return Predictions(out, self.name, value_col="prediction", score_col="score")

    def save_model(self, model: Any, path: Path) -> None:
        if getattr(model, "_linearml_engine", None) == "sklearn":
            import joblib

            joblib.dump(model, path / "model.joblib")
            (path / "model-engine.json").write_text(
                json.dumps(
                    {
                        "engine": "sklearn",
                        "model_spec": getattr(model, "_linearml_model_spec", {}),
                    },
                    indent=2,
                ),
                encoding="utf-8",
            )
            return
        _save_keras(model, path)

    def load_model(self, path: Path) -> Any:
        if (path / "model.joblib").is_file():
            import joblib

            model = joblib.load(path / "model.joblib")
            model._linearml_engine = "sklearn"  # type: ignore[attr-defined]
            metadata_path = path / "model-engine.json"
            if metadata_path.is_file():
                metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                model._linearml_model_spec = metadata.get("model_spec", {})  # type: ignore[attr-defined]
            return model
        return _load_keras(path)


class RankingTask(TabularSupervisedTask):
    """Pointwise binary ranking over (query, item, context) rows.

    Training remains pointwise binary cross-entropy (wide-&-deep tabular DNN).
    Evaluation additionally logs ``ndcg@k`` grouped by the first ``id_cols``
    entry (the query / user entity) so ranking quality is visible even though
    the loss is not listwise or pairwise.
    """

    objective: ClassVar[str] = "binary"
    ndcg_k: ClassVar[int] = 10

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        if getattr(model, "_linearml_engine", None) == "sklearn":
            model, metrics = super().fit(model, ds, cfg)
            train_df, val_df, test_df = self._split(ds, cfg)
            eval_df = test_df if len(test_df) else val_df if len(val_df) else train_df
            label = ds.spec.label
            assert label, "ranking task requires a label column"
            classes = list(model.classes_)
            positive_index = classes.index(1) if 1 in classes else -1
            scores = model.predict_proba(self._classical_features(eval_df, ds))[:, positive_index]
            group_col = ds.spec.id_cols[0] if ds.spec.id_cols else None
            if group_col and group_col in eval_df.columns:
                metrics[f"ndcg@{self.ndcg_k}"] = evaluation.ndcg_at_k(
                    eval_df[label].to_numpy(),
                    scores,
                    eval_df[group_col].astype(str).to_numpy(),
                    k=self.ndcg_k,
                )
            return model, metrics

        from linearml_erp.core.models import df_to_inputs

        train_df, val_df, test_df = self._split(ds, cfg)
        label = ds.spec.label
        assert label, "ranking task requires a label column"
        x_tr, y_tr = df_to_inputs(train_df, ds.spec), train_df[label].to_numpy()
        x_val, y_val = df_to_inputs(val_df, ds.spec), val_df[label].to_numpy()
        model.fit(
            x_tr,
            y_tr,
            validation_data=(x_val, y_val) if len(val_df) else None,
            epochs=cfg.epochs,
            batch_size=cfg.batch_size,
            verbose=0,
        )
        eval_df = test_df if len(test_df) else val_df if len(val_df) else train_df
        preds = model.predict(df_to_inputs(eval_df, ds.spec), verbose=0).ravel()
        metrics = self._metrics(eval_df[label].to_numpy(), preds)
        group_col = ds.spec.id_cols[0] if ds.spec.id_cols else None
        if group_col and group_col in eval_df.columns:
            metrics[f"ndcg@{self.ndcg_k}"] = evaluation.ndcg_at_k(
                eval_df[label].to_numpy(),
                preds,
                eval_df[group_col].astype(str).to_numpy(),
                k=self.ndcg_k,
            )
        return model, metrics


# --------------------------------------------------------------------------- #
# Anomaly (autoencoder)
# --------------------------------------------------------------------------- #
class AnomalyTask(BaseTask):
    quantile: ClassVar[float] = 0.99
    sql: ClassVar[str] = ""
    spec: ClassVar[FeatureSpec] = FeatureSpec()
    synth_rows: ClassVar[int] = 3000

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        frame = load_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            spec=self.spec,
            kind="none",
            n_rows=self.synth_rows,
            seed=self.default_config.seed,
        )
        return Dataset(frame=frame, spec=self.spec, kind="tabular")

    def _numeric(self, ds: Dataset, frame: pd.DataFrame | None = None) -> np.ndarray:
        source = ds.frame if frame is None else frame
        return (
            source[ds.spec.numeric]
            .apply(pd.to_numeric, errors="coerce")
            .fillna(0.0)
            .to_numpy(dtype="float32")
        )

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        if cfg.estimator:
            if cfg.estimator == "auto":
                raise ValueError("automatic anomaly model selection is not supported")
            from linearml_core.model_zoo import default_model_zoo
            from sklearn.pipeline import make_pipeline
            from sklearn.preprocessing import StandardScaler

            variation = default_model_zoo(seed=cfg.seed, cpu_threads=cfg.cpu_threads).get(
                cfg.estimator
            )
            if variation.problem_type != "anomaly":
                raise ValueError(
                    f"{cfg.estimator} is a {variation.problem_type} model, expected anomaly"
                )
            model = make_pipeline(StandardScaler(), variation.build(**_estimator_params(cfg)))
            model._linearml_engine = "sklearn-anomaly"  # type: ignore[attr-defined]
            model._linearml_model_spec = variation.metadata()  # type: ignore[attr-defined]
            return model
        from linearml_erp.core.models import build_autoencoder

        return build_autoencoder(len(ds.spec.numeric), learning_rate=cfg.learning_rate)

    def _anomaly_scores(self, model: Any, values: np.ndarray) -> np.ndarray:
        if hasattr(model, "decision_function"):
            return -np.asarray(model.decision_function(values), dtype=float).ravel()
        if hasattr(model, "score_samples"):
            return -np.asarray(model.score_samples(values), dtype=float).ravel()
        raise TypeError("anomaly estimator must implement decision_function or score_samples")

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        if getattr(model, "_linearml_engine", None) == "sklearn-anomaly":
            train, validation, test = _unsupervised_split(ds, cfg)
            x_train = self._numeric(ds, train)
            model.fit(x_train)
            train_scores = self._anomaly_scores(model, x_train)
            quantile = float(cfg.params.get("anomaly_quantile", self.quantile))
            if not math.isfinite(quantile) or not 0.0 < quantile < 1.0:
                raise ValueError("anomaly_quantile must be between zero and one")
            self._threshold = float(np.quantile(train_scores, quantile))
            evaluation_frame = test if len(test) else validation if len(validation) else train
            scores = self._anomaly_scores(model, self._numeric(ds, evaluation_frame))
            return model, {
                "engine_sklearn": 1.0,
                "threshold": self._threshold,
                "anomaly_rate": float(np.mean(scores >= self._threshold)),
                "anomaly_score_mean": float(np.mean(scores)),
                "anomaly_score_std": float(np.std(scores)),
                "training_rows": float(len(train)),
                "evaluation_validation_rows": float(len(validation)),
                "evaluation_test_rows": float(len(test)),
            }
        x = self._numeric(ds)
        model.get_layer("norm").adapt(x)
        model.fit(x, x, epochs=cfg.epochs, batch_size=cfg.batch_size, verbose=0)
        err = np.mean((model.predict(x, verbose=0) - x) ** 2, axis=1)
        self._threshold = float(np.quantile(err, self.quantile))
        return model, {"recon_mse": float(err.mean()), "threshold": self._threshold}

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        x = self._numeric(ds)
        if getattr(model, "_linearml_engine", None) == "sklearn-anomaly":
            err = self._anomaly_scores(model, x)
        else:
            err = np.mean((model.predict(x, verbose=0) - x) ** 2, axis=1)
        thr = getattr(self, "_threshold", float(np.quantile(err, self.quantile)))
        out = _ids_frame(ds)
        out["anomaly_score"] = err
        out["is_anomaly"] = (err >= thr).astype(int)
        return Predictions(out, self.name, value_col="anomaly_score", score_col="anomaly_score")

    def save_model(self, model: Any, path: Path) -> None:
        if getattr(model, "_linearml_engine", None) == "sklearn-anomaly":
            import joblib

            joblib.dump(model, path / "model.joblib")
            (path / "model-engine.json").write_text(
                json.dumps(
                    {
                        "engine": "sklearn-anomaly",
                        "model_spec": getattr(model, "_linearml_model_spec", {}),
                    },
                    indent=2,
                ),
                encoding="utf-8",
            )
        else:
            _save_keras(model, path)
        (path / "threshold.json").write_text(
            json.dumps({"threshold": getattr(self, "_threshold", 0.0)}), encoding="utf-8"
        )

    def load_model(self, path: Path) -> Any:
        if (path / "model.joblib").is_file():
            import joblib

            model = joblib.load(path / "model.joblib")
            model._linearml_engine = "sklearn-anomaly"  # type: ignore[attr-defined]
            metadata_path = path / "model-engine.json"
            if metadata_path.is_file():
                metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                model._linearml_model_spec = metadata.get("model_spec", {})  # type: ignore[attr-defined]
        else:
            model = _load_keras(path)
        meta = path / "threshold.json"
        if meta.exists():
            self._threshold = json.loads(meta.read_text(encoding="utf-8"))["threshold"]
        return model


# --------------------------------------------------------------------------- #
# Time-series forecasting (LSTM)
# --------------------------------------------------------------------------- #
class TimeSeriesForecastTask(BaseTask):
    id_col: ClassVar[str] = "series_id"
    date_col: ClassVar[str] = "ds"
    value_col: ClassVar[str] = "y"
    lookback: ClassVar[int] = 28
    horizon: ClassVar[int] = 7
    sql: ClassVar[str] = ""
    n_series: ClassVar[int] = 40
    length: ClassVar[int] = 200
    # Demand/revenue are non-negative; cashflow net can be negative — opt out there.
    clip_nonnegative: ClassVar[bool] = True
    # Append dow sin/cos as extra LSTM input channels (value stays channel 0).
    use_calendar_features: ClassVar[bool] = True
    # ERP forecast inputs represent daily totals; missing days are zero-activity days.
    frequency: ClassVar[str] = "D"
    fill_missing_periods: ClassVar[bool] = True

    @property
    def n_features(self) -> int:
        return 3 if self.use_calendar_features else 1

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        from linearml_erp.core.features.transforms import add_calendar_features

        frame = load_timeseries_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            id_col=self.id_col,
            date_col=self.date_col,
            value_col=self.value_col,
            n_series=self.n_series,
            length=self.length,
        )
        if self.fill_missing_periods:
            frame = self._regularize_frame(frame)
        if self.use_calendar_features and self.date_col in frame.columns:
            frame = add_calendar_features(frame, self.date_col)
        numeric = [self.value_col]
        if self.use_calendar_features:
            numeric = [self.value_col, "dow_sin", "dow_cos"]
        spec = FeatureSpec(id_cols=[self.id_col], numeric=numeric)
        return Dataset(frame=frame, spec=spec, kind="timeseries")

    def _regularize_frame(self, frame: pd.DataFrame) -> pd.DataFrame:
        if frame.empty:
            return frame
        work = frame[[self.id_col, self.date_col, self.value_col]].copy()
        work[self.date_col] = pd.to_datetime(work[self.date_col], errors="coerce")
        work[self.value_col] = pd.to_numeric(work[self.value_col], errors="coerce").fillna(0.0)
        work = work.dropna(subset=[self.id_col, self.date_col])
        groups: list[pd.DataFrame] = []
        for series_id, group in work.groupby(self.id_col, sort=False):
            daily = group.groupby(self.date_col, sort=True)[self.value_col].sum()
            index = pd.date_range(daily.index.min(), daily.index.max(), freq=self.frequency)
            regular = daily.reindex(index, fill_value=0.0).rename_axis(self.date_col).reset_index()
            regular[self.id_col] = series_id
            groups.append(regular[[self.id_col, self.date_col, self.value_col]])
        return pd.concat(groups, ignore_index=True) if groups else work.iloc[0:0]

    def _series_window_counts(
        self, lengths: list[int], val_fraction: float
    ) -> list[tuple[int, int, int, int]]:
        """Per series: windows, train windows, validation start, train end."""
        out: list[tuple[int, int, int, int]] = []
        for n in lengths:
            n_windows = n - self.lookback - self.horizon + 1
            if n_windows <= 0:
                out.append((0, 0, 0, 0))
                continue
            if val_fraction <= 0 or n_windows == 1:
                n_val = 0
            else:
                n_val = max(1, int(n_windows * val_fraction))
                n_val = min(n_val, n_windows - 1)
            val_start = n_windows - n_val
            n_train = val_start if n_val == 0 else max(0, val_start - self.horizon + 1)
            if n_train == 0:
                n_val = 0
                val_start = n_windows
                n_train = n_windows
            # Points used by training windows (inputs + targets).
            train_end = n_train + self.lookback + self.horizon - 1
            out.append((n_windows, n_train, val_start, train_end))
        return out

    def _feature_matrix(self, group: pd.DataFrame, mean: float, std: float) -> np.ndarray:
        """Build (T, n_features) with scaled y in channel 0 (+ optional calendar)."""
        from linearml_erp.core.features.transforms import calendar_feature_matrix

        raw = (
            pd.to_numeric(group[self.value_col], errors="coerce")
            .fillna(0.0)
            .to_numpy(dtype="float32")
        )
        scaled = ((raw - mean) / std).astype("float32")[:, None]
        if not self.use_calendar_features:
            return scaled
        cal = calendar_feature_matrix(group[self.date_col])
        return np.concatenate([scaled, cal], axis=1)

    def _windows(
        self, ds: Dataset, val_fraction: float = 0.0
    ) -> tuple[np.ndarray, np.ndarray, np.ndarray, np.ndarray, float, float]:
        """Build supervised windows with train-only scale and per-series time holdout.

        Scale (mean/std) is fit only on the training portion of each series
        (pooled). Validation windows are the last windows of each series, not
        the last rows of the concatenated array. When calendar features are on,
        X is multivariate ``(lookback, 1 + calendar_channels)``.
        """
        from linearml_erp.core.features.transforms import make_supervised_windows_multi

        frame = ds.frame.sort_values([self.id_col, self.date_col])
        groups: list[pd.DataFrame] = [g for _, g in frame.groupby(self.id_col, sort=False)]
        raw_groups = [
            pd.to_numeric(g[self.value_col], errors="coerce").fillna(0.0).to_numpy(dtype="float32")
            for g in groups
        ]

        counts = self._series_window_counts([len(s) for s in raw_groups], val_fraction)
        train_parts = [
            s[:train_end]
            for s, (_, n_train, _, train_end) in zip(raw_groups, counts, strict=True)
            if n_train > 0
        ]
        if train_parts:
            train_vals = np.concatenate(train_parts)
            mean, std = float(train_vals.mean()), float(train_vals.std() or 1.0)
        else:
            mean, std = 0.0, 1.0

        xs_tr, ys_tr, xs_va, ys_va = [], [], [], []
        n_feat = self.n_features
        for group, raw, (n_windows, n_train, val_start, _) in zip(
            groups, raw_groups, counts, strict=True
        ):
            if n_windows <= 0:
                continue
            feats = self._feature_matrix(group, mean, std)
            target = (raw - mean) / std
            wx, wy = make_supervised_windows_multi(feats, target, self.lookback, self.horizon)
            if n_train > 0:
                xs_tr.append(wx[:n_train])
                ys_tr.append(wy[:n_train])
            if val_start < n_windows:
                xs_va.append(wx[val_start:])
                ys_va.append(wy[val_start:])

        empty_x = np.empty((0, self.lookback, n_feat), dtype="float32")
        empty_y = np.empty((0, self.horizon), dtype="float32")
        x_tr = np.concatenate(xs_tr) if xs_tr else empty_x
        y_tr = np.concatenate(ys_tr) if ys_tr else empty_y
        x_va = np.concatenate(xs_va) if xs_va else empty_x.copy()
        y_va = np.concatenate(ys_va) if ys_va else empty_y.copy()
        return x_tr, y_tr, x_va, y_va, mean, std

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        if cfg.estimator:
            aliases = {
                "forecast.seasonal_naive": None,
                "forecast.ridge_direct": "regression.ridge",
                "forecast.hist_gradient_boosting_direct": ("regression.hist_gradient_boosting"),
                "regression.ridge": "regression.ridge",
                "regression.hist_gradient_boosting": "regression.hist_gradient_boosting",
            }
            if cfg.estimator not in aliases:
                choices = ", ".join(sorted(aliases))
                raise ValueError(
                    f"unsupported CPU forecast estimator {cfg.estimator!r}; choices: {choices}"
                )
            seasonal_period = int(cfg.params.get("seasonal_period", 7))
            if seasonal_period < 1:
                raise ValueError("seasonal_period must be positive")
            variation_name = aliases[cfg.estimator]
            if variation_name is None:
                return _SeasonalNaiveForecaster(horizon=self.horizon, period=seasonal_period)

            from linearml_core.model_zoo import default_model_zoo
            from sklearn.multioutput import MultiOutputRegressor
            from sklearn.pipeline import make_pipeline
            from sklearn.preprocessing import StandardScaler

            variation = default_model_zoo(seed=cfg.seed, cpu_threads=cfg.cpu_threads).get(
                variation_name
            )
            base = variation.build(**_estimator_params(cfg))
            estimator = MultiOutputRegressor(base, n_jobs=cfg.cpu_threads)
            model = make_pipeline(StandardScaler(), estimator)
            model._linearml_engine = "classical-forecast-direct"  # type: ignore[attr-defined]
            model._linearml_model_spec = {  # type: ignore[attr-defined]
                **variation.metadata(),
                "name": cfg.estimator,
                "base_model": variation.name,
                "problem_type": "forecasting",
                "strategy": "direct-multi-output",
            }
            return model
        from linearml_erp.core.models import build_lstm_forecaster

        return build_lstm_forecaster(
            self.lookback,
            self.horizon,
            n_features=self.n_features,
            learning_rate=cfg.learning_rate,
        )

    def _forecast_predict(self, model: Any, values: np.ndarray) -> np.ndarray:
        engine = getattr(model, "_linearml_engine", None)
        if engine == "classical-forecast-direct":
            return np.asarray(model.predict(values.reshape(len(values), -1)), dtype=float)
        return np.asarray(model.predict(values, verbose=0), dtype=float)

    def _seasonal_baseline(self, values: np.ndarray, period: int = 7) -> np.ndarray:
        return _SeasonalNaiveForecaster(horizon=self.horizon, period=period).predict(values)

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        x_tr, y_tr, x_va, y_va, mean, std = self._windows(ds, val_fraction=cfg.val_split)
        self._scale = (mean, std)
        if len(x_tr) == 0:
            return model, {"mae": float("nan"), "smape": float("nan")}
        engine = getattr(model, "_linearml_engine", None)
        if engine == "classical-forecast-direct":
            model.fit(x_tr.reshape(len(x_tr), -1), y_tr)
        elif engine == "classical-forecast-seasonal":
            model.fit(x_tr, y_tr)
        else:
            val_data = (x_va, y_va) if len(x_va) else None
            model.fit(
                x_tr,
                y_tr,
                validation_data=val_data,
                epochs=cfg.epochs,
                batch_size=cfg.batch_size,
                verbose=0,
            )
        eval_x, eval_y = (x_va, y_va) if len(x_va) else (x_tr, y_tr)
        pred = self._forecast_predict(model, eval_x) * std + mean
        true = eval_y * std + mean
        if self.clip_nonnegative:
            pred = np.clip(pred, 0, None)
        metrics = evaluation.forecast_metrics(true, pred)
        seasonal_period = int(cfg.params.get("seasonal_period", 7))
        naive = self._seasonal_baseline(eval_x, seasonal_period) * std + mean
        if self.clip_nonnegative:
            naive = np.clip(naive, 0, None)
        baseline = evaluation.forecast_metrics(true, naive)
        metrics.update(
            {
                "baseline_mae": baseline["mae"],
                "baseline_smape": baseline["smape"],
                "beats_baseline": float(metrics["mae"] < baseline["mae"]),
                "training_windows": float(len(x_tr)),
                "evaluation_validation_windows": float(len(x_va)),
                "engine_classical": float(
                    engine
                    in {
                        "classical-forecast-direct",
                        "classical-forecast-seasonal",
                    }
                ),
            }
        )
        return model, metrics

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        mean, std = getattr(self, "_scale", (0.0, 1.0))
        frame = ds.frame.sort_values([self.id_col, self.date_col])
        rows = []
        for sid, g in frame.groupby(self.id_col):
            if len(g) < self.lookback:
                continue
            feats = self._feature_matrix(g, mean, std)
            window = feats[-self.lookback :][None, ...]
            fc = self._forecast_predict(model, window).ravel() * std + mean
            if self.clip_nonnegative:
                fc = np.clip(fc, 0, None)
            pred_sum = float(fc.sum())
            # The forecast's first step is the period after the series' last one.
            last = pd.to_datetime(g[self.date_col], errors="coerce").max()
            start = last + pd.tseries.frequencies.to_offset(self.frequency)
            rows.append(
                {
                    self.id_col: sid,
                    "prediction": pred_sum,
                    "forecast": json.dumps([round(float(v), 3) for v in fc]),
                    "forecast_start": None if pd.isna(start) else start.date().isoformat(),
                }
            )
        out = pd.DataFrame(rows)
        return Predictions(out, self.name, value_col="prediction")

    def save_model(self, model: Any, path: Path) -> None:
        engine = getattr(model, "_linearml_engine", None)
        if engine in {"classical-forecast-direct", "classical-forecast-seasonal"}:
            import joblib

            joblib.dump(model, path / "model.joblib")
            (path / "model-engine.json").write_text(
                json.dumps(
                    {
                        "engine": engine,
                        "model_spec": getattr(model, "_linearml_model_spec", {}),
                    },
                    indent=2,
                ),
                encoding="utf-8",
            )
        else:
            _save_keras(model, path)
        mean, std = getattr(self, "_scale", (0.0, 1.0))
        (path / "scale.json").write_text(json.dumps({"mean": mean, "std": std}), encoding="utf-8")

    def load_model(self, path: Path) -> Any:
        if (path / "model.joblib").is_file():
            import joblib

            model = joblib.load(path / "model.joblib")
            metadata_path = path / "model-engine.json"
            if metadata_path.is_file():
                metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                model._linearml_engine = metadata["engine"]  # type: ignore[attr-defined]
                model._linearml_model_spec = metadata.get("model_spec", {})  # type: ignore[attr-defined]
        else:
            model = _load_keras(path)
        meta = path / "scale.json"
        if meta.exists():
            d = json.loads(meta.read_text(encoding="utf-8"))
            self._scale = (d["mean"], d["std"])
        return model


# --------------------------------------------------------------------------- #
# Text classification
# --------------------------------------------------------------------------- #
class TextClassifierTask(BaseTask):
    objective: ClassVar[str] = "binary"
    num_classes: ClassVar[int] = 2
    sql: ClassVar[str] = ""
    spec: ClassVar[FeatureSpec] = FeatureSpec()
    synth_rows: ClassVar[int] = 3000

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        kind = "multiclass" if self._configured_num_classes() > 2 else "binary"
        frame = load_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            spec=self.spec,
            kind=kind,
            n_rows=self.synth_rows,
            seed=self.default_config.seed,
        )
        return Dataset(frame=frame, spec=self.spec, kind="text")

    def _configured_num_classes(self) -> int:
        """Prefer FeatureSpec.cardinality[label], else the ClassVar fallback."""
        label = self.spec.label
        if label and self.spec.cardinality.get(label):
            return int(self.spec.cardinality[label])
        return int(self.num_classes)

    def _resolve_num_classes(self, ds: Dataset) -> int:
        """Derive class count from data cardinality, then spec, then ClassVar."""
        label = ds.spec.label
        if label and label in ds.frame.columns:
            vals = pd.to_numeric(ds.frame[label], errors="coerce").dropna()
            if len(vals):
                n_unique = int(vals.nunique())
                # 0-indexed integer labels → max+1; otherwise unique count.
                vmax = float(vals.max())
                if float(vals.min()) >= 0 and vmax == int(vmax):
                    n = max(n_unique, int(vmax) + 1)
                else:
                    n = n_unique
                if n >= 2:
                    return n
        return self._configured_num_classes()

    @property
    def text_col(self) -> str:
        return self._text_col

    def _texts(self, df: pd.DataFrame, ds: Dataset) -> np.ndarray:
        col = ds.spec.text[0]
        self._text_col = col
        return df[col].astype(str).to_numpy()

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        from linearml_erp.core.models import build_text_classifier

        train_df, _, _ = ds.split(cfg.val_split, cfg.test_split, cfg.seed)
        n_classes = self._resolve_num_classes(ds)
        self._fitted_num_classes = n_classes
        return build_text_classifier(
            n_classes, self._texts(train_df, ds), learning_rate=cfg.learning_rate
        )

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        train_df, val_df, test_df = ds.split(cfg.val_split, cfg.test_split, cfg.seed)
        label = ds.spec.label
        assert label
        n_classes = getattr(self, "_fitted_num_classes", None) or self._resolve_num_classes(ds)
        self._fitted_num_classes = n_classes
        model.fit(
            self._texts(train_df, ds),
            train_df[label].to_numpy(),
            validation_data=(self._texts(val_df, ds), val_df[label].to_numpy())
            if len(val_df)
            else None,
            epochs=cfg.epochs,
            batch_size=cfg.batch_size,
            verbose=0,
        )
        eval_df = test_df if len(test_df) else val_df if len(val_df) else train_df
        preds = model.predict(self._texts(eval_df, ds), verbose=0)
        if n_classes <= 2:
            metrics = evaluation.classification_metrics(eval_df[label].to_numpy(), preds.ravel())
        else:
            metrics = evaluation.accuracy_multiclass(eval_df[label].to_numpy(), preds.argmax(1))
        metrics["num_classes"] = float(n_classes)
        return model, metrics

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        preds = model.predict(self._texts(ds.frame, ds), verbose=0)
        out = _ids_frame(ds)
        n_classes = getattr(self, "_fitted_num_classes", None) or self._configured_num_classes()
        if n_classes <= 2:
            prob = preds.ravel()
            out["prediction"] = (prob >= 0.5).astype(int)
            out["score"] = prob
            return Predictions(out, self.name, value_col="prediction", score_col="score")
        out["prediction"] = preds.argmax(axis=1)
        out["confidence"] = preds.max(axis=1)
        return Predictions(out, self.name, value_col="prediction", score_col="confidence")

    def save_model(self, model: Any, path: Path) -> None:
        _save_keras(model, path)

    def load_model(self, path: Path) -> Any:
        return _load_keras(path)


# --------------------------------------------------------------------------- #
# Text embedding (for pgvector semantic search)
# --------------------------------------------------------------------------- #
class TextEmbeddingTask(BaseTask):
    dim: ClassVar[int] = 128
    sql: ClassVar[str] = ""
    spec: ClassVar[FeatureSpec] = FeatureSpec()
    synth_rows: ClassVar[int] = 2000

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        frame = load_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            spec=self.spec,
            kind="none",
            n_rows=self.synth_rows,
            seed=self.default_config.seed,
        )
        return Dataset(frame=frame, spec=self.spec, kind="text")

    def _texts(self, ds: Dataset) -> np.ndarray:
        return ds.frame[ds.spec.text[0]].astype(str).to_numpy()

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        from linearml_erp.core.models import build_text_embedder

        return build_text_embedder(self._texts(ds), dim=self.dim)

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        # Unsupervised: vectorizer is adapted at build time.
        return model, {"n_docs": float(len(ds)), "dim": float(self.dim)}

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        vecs = model.predict(self._texts(ds), verbose=0)
        out = _ids_frame(ds)
        out["embedding"] = [json.dumps([round(float(v), 6) for v in row]) for row in vecs]
        return Predictions(out, self.name, value_col="embedding")

    def save_model(self, model: Any, path: Path) -> None:
        _save_keras(model, path)

    def load_model(self, path: Path) -> Any:
        return _load_keras(path)


# --------------------------------------------------------------------------- #
# Clustering (autoencoder + KMeans)
# --------------------------------------------------------------------------- #
class ClusteringTask(BaseTask):
    n_clusters: ClassVar[int] = 5
    sql: ClassVar[str] = ""
    spec: ClassVar[FeatureSpec] = FeatureSpec()
    synth_rows: ClassVar[int] = 3000

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        frame = load_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            spec=self.spec,
            kind="none",
            n_rows=self.synth_rows,
            seed=self.default_config.seed,
        )
        return Dataset(frame=frame, spec=self.spec, kind="tabular")

    def _numeric(self, ds: Dataset, frame: pd.DataFrame | None = None) -> np.ndarray:
        source = ds.frame if frame is None else frame
        return (
            source[ds.spec.numeric]
            .apply(pd.to_numeric, errors="coerce")
            .fillna(0.0)
            .to_numpy(dtype="float32")
        )

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        if cfg.estimator:
            if cfg.estimator == "auto":
                raise ValueError("automatic clustering model selection is not supported")
            from linearml_core.model_zoo import default_model_zoo
            from sklearn.pipeline import make_pipeline
            from sklearn.preprocessing import StandardScaler

            variation = default_model_zoo(seed=cfg.seed, cpu_threads=cfg.cpu_threads).get(
                cfg.estimator
            )
            if variation.problem_type != "clustering":
                raise ValueError(
                    f"{cfg.estimator} is a {variation.problem_type} model, expected clustering"
                )
            params = _estimator_params(cfg)
            if cfg.estimator == "clustering.gaussian_mixture":
                params.setdefault("n_components", self.n_clusters)
            else:
                params.setdefault("n_clusters", self.n_clusters)
            estimator = variation.build(**params)
            if cfg.estimator == "clustering.agglomerative":
                estimator = _InductiveAgglomerative(estimator)
            model = make_pipeline(StandardScaler(), estimator)
            model._linearml_engine = "sklearn-clustering"  # type: ignore[attr-defined]
            model._linearml_model_spec = variation.metadata()  # type: ignore[attr-defined]
            return model
        from linearml_erp.core.models import build_autoencoder

        latent = int(cfg.params.get("latent", 8))
        return build_autoencoder(
            len(ds.spec.numeric), latent=latent, learning_rate=cfg.learning_rate
        )

    def _encoder(self, model: Any) -> Any:
        import tensorflow as tf

        return tf.keras.Model(model.inputs, model.get_layer("latent").output)

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        from sklearn.metrics import silhouette_score

        if getattr(model, "_linearml_engine", None) == "sklearn-clustering":
            train, validation, test = _unsupervised_split(ds, cfg)
            x_train = self._numeric(ds, train)
            model.fit(x_train)
            evaluation_frame = test if len(test) else validation if len(validation) else train
            evaluation_values = self._numeric(ds, evaluation_frame)
            labels = np.asarray(model.predict(evaluation_values), dtype=int)
            unique = np.unique(labels)
            evaluation_geometry = model.steps[0][1].transform(evaluation_values)
            silhouette = (
                float(silhouette_score(evaluation_geometry, labels))
                if 1 < len(unique) < len(evaluation_values)
                else float("nan")
            )
            distances = self._cluster_distances(model, evaluation_values)
            final = model.steps[-1][1]
            return model, {
                "engine_sklearn": 1.0,
                "n_clusters": float(len(unique)),
                "silhouette": silhouette,
                "mean_distance": float(np.mean(distances)),
                "inertia": float(getattr(final, "inertia_", float("nan"))),
                "training_rows": float(len(train)),
                "evaluation_validation_rows": float(len(validation)),
                "evaluation_test_rows": float(len(test)),
            }

        from sklearn.cluster import KMeans

        x = self._numeric(ds)
        model.get_layer("norm").adapt(x)
        model.fit(x, x, epochs=cfg.epochs, batch_size=cfg.batch_size, verbose=0)
        latent = self._encoder(model).predict(x, verbose=0)
        km = KMeans(n_clusters=self.n_clusters, n_init=10, random_state=cfg.seed).fit(latent)
        self._kmeans = km
        sample_size = min(len(latent), 2000)
        rng = np.random.default_rng(cfg.seed)
        sample_indices = (
            rng.choice(len(latent), size=sample_size, replace=False)
            if sample_size < len(latent)
            else np.arange(len(latent))
        )
        sample_labels = km.labels_[sample_indices]
        silhouette = (
            float(silhouette_score(latent[sample_indices], sample_labels))
            if len(np.unique(sample_labels)) > 1 and sample_size > self.n_clusters
            else float("nan")
        )
        return model, {
            "inertia": float(km.inertia_),
            "n_clusters": float(self.n_clusters),
            "silhouette": silhouette,
            "silhouette_rows": float(sample_size),
        }

    def _cluster_distances(self, model: Any, values: np.ndarray) -> np.ndarray:
        if hasattr(model, "transform"):
            transformed = np.asarray(model.transform(values), dtype=float)
            return transformed.min(axis=1) if transformed.ndim == 2 else transformed.ravel()
        if hasattr(model, "score_samples"):
            return -np.asarray(model.score_samples(values), dtype=float).ravel()
        return np.zeros(len(values), dtype=float)

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        if getattr(model, "_linearml_engine", None) == "sklearn-clustering":
            values = self._numeric(ds)
            labels = model.predict(values)
            dist = self._cluster_distances(model, values)
            out = _ids_frame(ds)
            out["prediction"] = labels
            out["distance"] = dist
            return Predictions(out, self.name, value_col="prediction", score_col="distance")
        latent = self._encoder(model).predict(self._numeric(ds), verbose=0)
        km = self._kmeans
        labels = km.predict(latent)
        dist = np.min(km.transform(latent), axis=1)
        out = _ids_frame(ds)
        out["prediction"] = labels
        out["distance"] = dist
        return Predictions(out, self.name, value_col="prediction", score_col="distance")

    def save_model(self, model: Any, path: Path) -> None:
        import joblib

        if getattr(model, "_linearml_engine", None) == "sklearn-clustering":
            joblib.dump(model, path / "model.joblib")
            (path / "model-engine.json").write_text(
                json.dumps(
                    {
                        "engine": "sklearn-clustering",
                        "model_spec": getattr(model, "_linearml_model_spec", {}),
                    },
                    indent=2,
                ),
                encoding="utf-8",
            )
            return
        _save_keras(model, path)
        joblib.dump(self._kmeans, path / "kmeans.joblib")

    def load_model(self, path: Path) -> Any:
        import joblib

        if (path / "model.joblib").is_file() and not (path / "model.keras").is_file():
            model = joblib.load(path / "model.joblib")
            model._linearml_engine = "sklearn-clustering"  # type: ignore[attr-defined]
            metadata_path = path / "model-engine.json"
            if metadata_path.is_file():
                metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                model._linearml_model_spec = metadata.get("model_spec", {})  # type: ignore[attr-defined]
            return model
        model = _load_keras(path)
        self._kmeans = joblib.load(path / "kmeans.joblib")
        return model


# --------------------------------------------------------------------------- #
# Retrieval (TFRS two-tower, popularity fallback)
# --------------------------------------------------------------------------- #
class RetrievalTask(BaseTask):
    user_col: ClassVar[str] = "user_id"
    item_col: ClassVar[str] = "item_id"
    top_k: ClassVar[int] = 10
    embed_dim: ClassVar[int] = 32
    sql: ClassVar[str] = ""
    n_users: ClassVar[int] = 400
    n_items: ClassVar[int] = 200
    n_events: ClassVar[int] = 8000

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        frame = load_interactions_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            user_col=self.user_col,
            item_col=self.item_col,
            n_users=self.n_users,
            n_items=self.n_items,
            n_events=self.n_events,
        )
        spec = FeatureSpec(id_cols=[self.user_col])
        return Dataset(frame=frame, spec=spec, kind="interactions")

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        # Model is constructed inside fit (needs vocabularies); nothing to build here.
        return None

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        from linearml_erp.core.logging import get_logger

        frame = ds.frame
        top = frame[self.item_col].astype(str).value_counts().head(self.top_k).index.tolist()
        self._top = top
        known_users = set(frame[self.user_col].astype(str).unique())
        self._known_users = known_users
        try:
            import tensorflow as tf
            import tensorflow_recommenders as tfrs

            users = frame[self.user_col].astype(str).to_numpy()
            items = frame[self.item_col].astype(str).to_numpy()
            unique_items = np.unique(items)
            user_vocab = tf.keras.layers.StringLookup(vocabulary=np.unique(users))
            item_vocab = tf.keras.layers.StringLookup(vocabulary=unique_items)

            user_model = tf.keras.Sequential(
                [
                    user_vocab,
                    tf.keras.layers.Embedding(user_vocab.vocabulary_size(), self.embed_dim),
                ]
            )
            item_model = tf.keras.Sequential(
                [
                    item_vocab,
                    tf.keras.layers.Embedding(item_vocab.vocabulary_size(), self.embed_dim),
                ]
            )
            item_ds = tf.data.Dataset.from_tensor_slices(unique_items).batch(128)
            metric = tfrs.metrics.FactorizedTopK(candidates=item_ds.map(item_model))
            retrieval = tfrs.tasks.Retrieval(metrics=metric)

            class TwoTower(tfrs.Model):
                def __init__(self) -> None:
                    super().__init__()
                    self.user_model = user_model
                    self.item_model = item_model
                    self.task = retrieval

                def compute_loss(self, features, training=False):
                    return self.task(self.user_model(features["u"]), self.item_model(features["i"]))

            tt = TwoTower()
            tt.compile(optimizer=tf.keras.optimizers.Adagrad(0.1))
            train = (
                tf.data.Dataset.from_tensor_slices({"u": users, "i": items})
                .shuffle(10_000)
                .batch(1024)
            )
            tt.fit(train, epochs=max(1, cfg.epochs // 3), verbose=0)

            index = tfrs.layers.factorized_top_k.BruteForce(tt.user_model, k=self.top_k)
            index.index_from_dataset(item_ds.map(lambda x: (x, tt.item_model(x))))
            _ = index(tf.constant([users[0]]))  # build
            self._mode = "tfrs"
            metrics: dict[str, float] = {
                "n_events": float(len(frame)),
                "n_items": float(len(unique_items)),
                "score_mode": 1.0,  # tfrs
            }
            # Cheap recall-like probe on a small batch (FactorizedTopK).
            try:
                probe = train.take(2)
                eval_out = tt.evaluate(probe, return_dict=True, verbose=0)
                for key, value in eval_out.items():
                    key_l = key.lower()
                    if "factorized_top_k" in key_l or "recall" in key_l or "top_k" in key_l:
                        metrics[key] = float(value)
            except Exception as eval_exc:
                get_logger(__name__).warning("retrieval.tfrs_metric_skip", error=str(eval_exc))
            return index, metrics
        except Exception as exc:
            import logging as _logging

            get_logger(__name__).warning("retrieval.popularity_fallback", error=str(exc))
            _logging.getLogger(__name__).warning(
                "retrieval TFRS failed; using popularity fallback",
                exc_info=exc,
            )
            self._mode = "popularity"
            return {"top": top}, {
                "n_events": float(len(frame)),
                "n_items": float(frame[self.item_col].nunique()),
                "fallback": "popularity",
                "score_mode": 0.0,
            }

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        users = ds.frame[self.user_col].astype(str).drop_duplicates().to_numpy()
        top = model["top"] if isinstance(model, dict) else getattr(self, "_top", [])
        known = getattr(self, "_known_users", None)
        rows = []
        if getattr(self, "_mode", "popularity") == "tfrs":
            import tensorflow as tf

            for u in users:
                if known is not None and u not in known:
                    # Cold-start / unknown basket → popularity.
                    rows.append({self.user_col: u, "recommendations": json.dumps(top)})
                    continue
                _, items = model(tf.constant([u]))
                recs = [x.decode() if isinstance(x, bytes) else str(x) for x in items.numpy()[0]]
                rows.append({self.user_col: u, "recommendations": json.dumps(recs)})
        else:
            for u in users:
                rows.append({self.user_col: u, "recommendations": json.dumps(top)})
        out = pd.DataFrame(rows)
        return Predictions(out, self.name, value_col="recommendations")

    def save_model(self, model: Any, path: Path) -> None:
        mode = getattr(self, "_mode", "popularity")
        (path / "mode.json").write_text(
            json.dumps(
                {
                    "mode": mode,
                    "known_users": sorted(getattr(self, "_known_users", set())),
                }
            ),
            encoding="utf-8",
        )
        # Always persist popularity for cold-start / unknown basket_id.
        (path / "popularity.json").write_text(
            json.dumps({"top": getattr(self, "_top", [])}), encoding="utf-8"
        )
        if mode == "tfrs":
            import tensorflow as tf

            tf.saved_model.save(model, str(path / "index"))

    def load_model(self, path: Path) -> Any:
        meta = json.loads((path / "mode.json").read_text(encoding="utf-8"))
        self._mode = meta["mode"]
        self._known_users = set(meta.get("known_users") or [])
        pop_path = path / "popularity.json"
        if pop_path.exists():
            self._top = json.loads(pop_path.read_text(encoding="utf-8")).get("top", [])
        else:
            self._top = []
        if self._mode == "tfrs":
            import tensorflow as tf

            return tf.saved_model.load(str(path / "index"))
        return {"top": self._top}


# --------------------------------------------------------------------------- #
# Vision classifier (transfer learning)
# --------------------------------------------------------------------------- #
class VisionClassifierTask(BaseTask):
    img_size: ClassVar[int] = 160
    num_classes: ClassVar[int] = 2
    _artifact_scope: str | None = None

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        # Images come from a Label Studio export dir (or a synthetic smoke set);
        # the frame is just a placeholder so the uniform lifecycle holds.
        self._artifact_scope = ctx.artifact_scope
        mark_data_source("labeled_images" if self._has_images() else "synthetic")
        return Dataset(
            frame=pd.DataFrame({"index": []}),
            spec=FeatureSpec(id_cols=["index"]),
            kind="vision",
        )

    def prepare_scoring_data(self, ctx: TenantCtx) -> Dataset:
        ds = self.prepare_data(ctx)
        mark_data_source("infer_images")  # predict reads infer_dir, never the training set
        return ds

    @property
    def labeled_dir(self) -> Path:
        return vision_files.task_dir("labeled", self.name, self._artifact_scope)

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        from linearml_erp.core.models import build_vision_classifier

        return build_vision_classifier(
            self.num_classes, img_size=self.img_size, learning_rate=cfg.learning_rate
        )

    def _has_images(self) -> bool:
        return vision_files.has_images(self.labeled_dir)

    def _datasets(self, cfg: TaskConfig) -> tuple[Any, Any]:
        import tensorflow as tf

        if self._has_images():
            train = tf.keras.utils.image_dataset_from_directory(
                self.labeled_dir,
                image_size=(self.img_size, self.img_size),
                batch_size=cfg.batch_size,
                validation_split=cfg.val_split,
                subset="training",
                seed=cfg.seed,
            )
            val = tf.keras.utils.image_dataset_from_directory(
                self.labeled_dir,
                image_size=(self.img_size, self.img_size),
                batch_size=cfg.batch_size,
                validation_split=cfg.val_split,
                subset="validation",
                seed=cfg.seed,
            )
            return train, val
        # Synthetic image smoke set so training still runs end-to-end.
        from linearml_erp.core.logging import get_logger

        get_logger(__name__).warning("vision.needs_labeled_data", dir=str(self.labeled_dir))
        n = 128
        x = tf.random.uniform((n, self.img_size, self.img_size, 3))
        y = tf.random.uniform((n,), maxval=self.num_classes, dtype=tf.int32)
        ds = tf.data.Dataset.from_tensor_slices((x, y)).batch(cfg.batch_size)
        return ds, ds

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        train, val = self._datasets(cfg)
        hist = model.fit(train, validation_data=val, epochs=cfg.epochs, verbose=0)
        acc = float(hist.history.get("val_accuracy", [float("nan")])[-1])
        return model, {"val_accuracy": acc}

    @property
    def infer_dir(self) -> Path:
        """Directory of images intended for production scoring (not train labels)."""
        return vision_files.task_dir("infer", self.name, self._artifact_scope)

    def _infer_image_paths(self, ds: Dataset) -> list[Path]:
        """Resolve inference paths from the frame or ``infer_dir`` (never train SQL)."""
        return vision_files.infer_image_paths(ds.frame, self.infer_dir)

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        from linearml_erp.core.logging import get_logger

        log = get_logger(__name__)
        paths = self._infer_image_paths(ds)
        if not paths:
            log.warning(
                "vision.predict_no_infer_images",
                task=self.name,
                infer_dir=str(self.infer_dir),
                hint="Provide image_path column or place files under data/infer/<task>; "
                "refusing to score the training labeled_dir as production predictions",
            )
            empty = pd.DataFrame(columns=["index", "image_path", "prediction", "confidence"])
            return Predictions(empty, self.name, value_col="prediction", score_col="confidence")

        import tensorflow as tf

        images = []
        for path in paths:
            raw = tf.io.read_file(str(path))
            img = tf.io.decode_image(raw, channels=3, expand_animations=False)
            img = tf.image.resize(img, (self.img_size, self.img_size))
            images.append(img)
        batch = tf.stack(images)
        preds = model.predict(batch, verbose=0)
        if self.num_classes <= 2:
            cls = (preds.ravel() >= 0.5).astype(int)
            conf = np.maximum(preds.ravel(), 1.0 - preds.ravel())  # in the predicted class
        else:
            cls = preds.argmax(axis=1)
            conf = preds.max(axis=1)
        out = pd.DataFrame(
            {
                "index": range(len(cls)),
                "image_path": [str(p) for p in paths],
                "prediction": cls,
                "confidence": conf,
            }
        )
        return Predictions(out, self.name, value_col="prediction", score_col="confidence")

    def save_model(self, model: Any, path: Path) -> None:
        _save_keras(model, path)

    def load_model(self, path: Path) -> Any:
        return _load_keras(path)

    # ----- on-device export (edge/PWA inference) ----- #
    def _latest_model(self) -> tuple[Any, Path]:
        from linearml_erp.core import registry

        version_dir = registry.latest_dir(self.name)
        if version_dir is None:
            raise RuntimeError(f"Train '{self.name}' before exporting it")
        return self.load_model(version_dir), version_dir

    def export_tflite(self, out_path: Path | None = None) -> Path:
        """Convert the latest trained model to a ``.tflite`` flatbuffer."""
        import tempfile

        import tensorflow as tf

        from linearml_erp.core.logging import get_logger

        model, version_dir = self._latest_model()
        # Keras 3 -> TF SavedModel -> TFLite is the most reliable conversion path.
        with tempfile.TemporaryDirectory() as tmp_dir:
            saved = Path(tmp_dir) / "saved_model"
            model.export(str(saved))
            converter = tf.lite.TFLiteConverter.from_saved_model(str(saved))
            converter.optimizations = [tf.lite.Optimize.DEFAULT]
            tflite_bytes = converter.convert()
        out = Path(out_path or (version_dir / "model.tflite"))
        out.write_bytes(tflite_bytes)
        get_logger(__name__).info("vision.tflite_exported", task=self.name, out=str(out))
        return out

    def export_tfjs(self, out_dir: Path | None = None) -> Path:
        """Convert the latest trained model to a TensorFlow.js bundle (browser/PWA)."""
        import tensorflowjs as tfjs

        from linearml_erp.core.logging import get_logger

        model, version_dir = self._latest_model()
        out = Path(out_dir or (version_dir / "tfjs_model"))
        tfjs.converters.save_keras_model(model, str(out))
        get_logger(__name__).info("vision.tfjs_exported", task=self.name, out=str(out))
        return out
