"""Clustering model archetype (autoencoder + KMeans and classical clusterers)."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any, ClassVar

import numpy as np
import pandas as pd
from sklearn.base import BaseEstimator, ClusterMixin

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
