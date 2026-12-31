"""Anomaly detection model archetype (autoencoder + classical detectors)."""

from __future__ import annotations

import json
import math
from pathlib import Path
from typing import Any, ClassVar

import numpy as np
import pandas as pd

from linearml_erp.core.archetypes.common import (
    _estimator_params,
    _ids_frame,
    _load_keras,
    _save_keras,
    _unsupervised_split,
)
from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.data_access import load_or_synthesize
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx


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
            model._linearml_engine = "sklearn-anomaly"
            model._linearml_model_spec = variation.metadata()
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
        train, validation, test = _unsupervised_split(ds, cfg)
        x_train = self._numeric(ds, train)
        model.get_layer("norm").adapt(x_train)
        x_val = self._numeric(ds, validation) if len(validation) else None
        model.fit(
            x_train,
            x_train,
            validation_data=(x_val, x_val) if x_val is not None else None,
            epochs=cfg.epochs,
            batch_size=cfg.batch_size,
            verbose=0,
        )
        threshold_frame = validation if len(validation) else train
        x_threshold = self._numeric(ds, threshold_frame)
        thr_err = np.mean((model.predict(x_threshold, verbose=0) - x_threshold) ** 2, axis=1)
        self._threshold = float(np.quantile(thr_err, self.quantile))
        eval_frame = test if len(test) else validation if len(validation) else train
        x_eval = self._numeric(ds, eval_frame)
        err = np.mean((model.predict(x_eval, verbose=0) - x_eval) ** 2, axis=1)
        return model, {
            "recon_mse": float(err.mean()),
            "threshold": self._threshold,
            "training_rows": float(len(train)),
            "evaluation_validation_rows": float(len(validation)),
            "evaluation_test_rows": float(len(test)),
        }

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        if not hasattr(self, "_threshold") or self._threshold is None:
            raise RuntimeError(
                f"Anomaly threshold is unset for '{self.name}'. "
                "Fit or load the model before predicting."
            )
        thr = float(self._threshold)
        x = self._numeric(ds)
        if getattr(model, "_linearml_engine", None) == "sklearn-anomaly":
            err = self._anomaly_scores(model, x)
        else:
            err = np.mean((model.predict(x, verbose=0) - x) ** 2, axis=1)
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
            model._linearml_engine = "sklearn-anomaly"
            metadata_path = path / "model-engine.json"
            if metadata_path.is_file():
                metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                model._linearml_model_spec = metadata.get("model_spec", {})
        else:
            model = _load_keras(path)
        meta = path / "threshold.json"
        if meta.exists():
            self._threshold = json.loads(meta.read_text(encoding="utf-8"))["threshold"]
        return model
