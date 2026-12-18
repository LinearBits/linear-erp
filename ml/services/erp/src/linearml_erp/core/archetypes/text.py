"""Text classification and text embedding model archetypes."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any, ClassVar

import numpy as np
import pandas as pd

from linearml_erp.core import evaluation
from linearml_erp.core.archetypes.common import _ids_frame, _load_keras, _save_keras
from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.data_access import load_or_synthesize
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx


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
        preds = np.asarray(model.predict(self._texts(ds.frame, ds), verbose=0))
        out = _ids_frame(ds)
        fitted = getattr(self, "_fitted_num_classes", None)
        if preds.ndim == 2 and preds.shape[1] > 1:
            n_classes = int(preds.shape[1])
        elif preds.ndim == 2 and preds.shape[1] == 1:
            n_classes = 2
        elif fitted is not None:
            n_classes = int(fitted)
        elif preds.ndim == 1:
            n_classes = 2
        else:
            n_classes = self._configured_num_classes()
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
        fitted = getattr(self, "_fitted_num_classes", None)
        if fitted is not None:
            (path / "text-meta.json").write_text(
                json.dumps({"fitted_num_classes": int(fitted)}),
                encoding="utf-8",
            )

    def load_model(self, path: Path) -> Any:
        model = _load_keras(path)
        meta = path / "text-meta.json"
        if meta.is_file():
            data = json.loads(meta.read_text(encoding="utf-8"))
            if data.get("fitted_num_classes") is not None:
                self._fitted_num_classes = int(data["fitted_num_classes"])
        return model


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
