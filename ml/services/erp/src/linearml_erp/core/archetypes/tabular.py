"""Tabular supervised and pointwise ranking model archetypes."""

from __future__ import annotations

import json
import math
from pathlib import Path
from types import SimpleNamespace
from typing import Any, ClassVar, Literal, cast

import numpy as np
import pandas as pd

from linearml_erp.core import evaluation
from linearml_erp.core.archetypes.common import _ids_frame, _load_keras, _save_keras
from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.data_access import load_or_synthesize
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx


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
        problem_type: Literal["classification", "regression"] = (
            "regression" if self.objective == "regression" else "classification"
        )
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
        model._linearml_engine = "sklearn"
        model._linearml_model_spec = variation.metadata()
        return model

    def _binary_positive_proba(self, model: Any, features: pd.DataFrame) -> np.ndarray:
        classes = list(model.classes_)
        if 1 not in classes:
            return np.zeros(len(features), dtype=float)
        return np.asarray(model.predict_proba(features)[:, classes.index(1)], dtype=float)

    def _require_binary_classes(self, y: np.ndarray) -> None:
        unique = np.unique(y)
        if len(unique) < 2:
            raise ValueError(
                f"{self.name}: binary classifier requires both classes in training data, "
                f"got {unique.tolist()}"
            )

    def _evaluate_classical(self, model: Any, frame: pd.DataFrame, ds: Dataset) -> dict[str, float]:
        label = ds.spec.label
        assert label, "supervised task requires a label column"
        features = self._classical_features(frame, ds)
        y_true = frame[label].to_numpy()
        if self.objective == "regression":
            return evaluation.regression_metrics(y_true, model.predict(features))
        if self.objective == "multiclass":
            return evaluation.accuracy_multiclass(y_true, model.predict(features))
        probabilities = self._binary_positive_proba(model, features)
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
        problem_type: Literal["classification", "regression"] = (
            "regression" if self.objective == "regression" else "classification"
        )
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
            cast(Any, zoo),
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
        if champion.score is None:
            raise RuntimeError(f"champion model {champion.model} returned no score")

        selected = zoo.get(champion.model)
        final_preprocessor = build_tabular_preprocessor(
            numeric_columns=list(ds.spec.numeric),
            categorical_columns=list(ds.spec.categorical),
            dense=True,
            minimum_category_frequency=2,
        )
        model = make_pipeline(final_preprocessor, selected.build())
        fit_df = pd.concat([train_df, val_df], ignore_index=True) if len(test_df) else train_df
        if self.objective == "binary":
            self._require_binary_classes(fit_df[label].to_numpy())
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
        model._linearml_engine = "sklearn"
        model._linearml_model_spec = {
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
            y_train = train_df[label].to_numpy()
            if self.objective == "binary":
                self._require_binary_classes(y_train)
            model.fit(self._classical_features(train_df, ds), y_train)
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
            probability = self._binary_positive_proba(model, features)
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
            model._linearml_engine = "sklearn"
            metadata_path = path / "model-engine.json"
            if metadata_path.is_file():
                metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                model._linearml_model_spec = metadata.get("model_spec", {})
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
            scores = self._binary_positive_proba(model, self._classical_features(eval_df, ds))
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
