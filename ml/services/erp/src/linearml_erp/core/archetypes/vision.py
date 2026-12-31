"""Vision classification model archetype (MobileNetV2 transfer learning)."""

from __future__ import annotations

from importlib import import_module
from pathlib import Path
from typing import Any, ClassVar

import numpy as np
import pandas as pd

from linearml_erp.core import vision_files
from linearml_erp.core.archetypes.common import _load_keras, _save_keras
from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.data_access import mark_data_source
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx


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
        tf: Any = import_module("tensorflow")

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
    def _latest_model(self, scope: str | None = None) -> tuple[Any, Path]:
        from linearml_erp.core import registry

        resolved_scope = self._artifact_scope if scope is None else scope
        version_dir = registry.latest_dir(self.name, scope=resolved_scope)
        if version_dir is None:
            raise RuntimeError(f"Train '{self.name}' before exporting it")
        return self.load_model(version_dir), version_dir

    def export_tflite(self, out_path: Path | None = None, *, scope: str | None = None) -> Path:
        """Convert the latest trained model to a ``.tflite`` flatbuffer."""
        import tempfile

        import tensorflow as tf

        from linearml_erp.core.logging import get_logger

        model, version_dir = self._latest_model(scope=scope)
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

    def export_tfjs(self, out_dir: Path | None = None, *, scope: str | None = None) -> Path:
        """Convert the latest trained model to a TensorFlow.js bundle (browser/PWA)."""
        import tensorflowjs as tfjs

        from linearml_erp.core.logging import get_logger

        model, version_dir = self._latest_model(scope=scope)
        out = Path(out_dir or (version_dir / "tfjs_model"))
        tfjs.converters.save_keras_model(model, str(out))
        get_logger(__name__).info("vision.tfjs_exported", task=self.name, out=str(out))
        return out
