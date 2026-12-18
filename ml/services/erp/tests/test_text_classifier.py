"""Regression tests for TextClassifierTask _fitted_num_classes persistence and decoding."""

from __future__ import annotations

import json
from pathlib import Path

import joblib
import numpy as np
import pandas as pd
import pytest

from linearml_erp.core.archetypes import text as text_archetype
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.core.task_types import TextClassifierTask


class _EightClassConfiguredTextTask(TextClassifierTask):
    name = "tests.text_eight_class_configured"
    objective = "multiclass"
    num_classes = 8
    spec = FeatureSpec(
        id_cols=["id"],
        text=["body"],
        label="category",
        cardinality={"category": 8},
    )


class _FakeBinarySigmoidModel:
    """Deterministic binary sigmoid stub producing (N, 1) probabilities."""

    def fit(self, x, y, validation_data=None, epochs=1, batch_size=32, verbose=0):
        del x, y, validation_data, epochs, batch_size, verbose
        return self

    def predict(self, texts, verbose=0):
        del verbose
        probs = [0.85 if "urgent" in str(t).lower() else 0.12 for t in texts]
        return np.asarray(probs, dtype="float32")[:, None]


def _binary_text_dataset() -> Dataset:
    rows = []
    for idx in range(40):
        is_urgent = idx % 2 == 1
        rows.append(
            {
                "id": f"doc-{idx}",
                "body": "urgent billing escalation" if is_urgent else "routine status update",
                "category": 1 if is_urgent else 0,
            }
        )
    return Dataset(frame=pd.DataFrame(rows), spec=_EightClassConfiguredTextTask.spec, kind="text")


def test_text_classifier_roundtrip_persists_binary_fitted_num_classes(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(
        text_archetype,
        "_save_keras",
        lambda model, path: joblib.dump(model, path / "stub.joblib"),
    )
    monkeypatch.setattr(
        text_archetype,
        "_load_keras",
        lambda path: joblib.load(path / "stub.joblib"),
    )

    ds = _binary_text_dataset()
    cfg = TaskConfig(epochs=1, batch_size=16, val_split=0.2, test_split=0.2, seed=7)

    trainer = _EightClassConfiguredTextTask()
    assert trainer._configured_num_classes() == 8
    assert trainer._resolve_num_classes(ds) == 2

    model, metrics = trainer.fit(_FakeBinarySigmoidModel(), ds, cfg)
    assert metrics["num_classes"] == 2.0
    before = trainer.predict(model, ds)
    assert before.score_col == "score"
    assert set(before.frame["prediction"].tolist()) == {0, 1}

    artifact_dir = tmp_path / "text_artifact"
    artifact_dir.mkdir()
    trainer.save_model(model, artifact_dir)
    meta = json.loads((artifact_dir / "text-meta.json").read_text(encoding="utf-8"))
    assert meta == {"fitted_num_classes": 2}

    fresh_task = _EightClassConfiguredTextTask()
    loaded_model = fresh_task.load_model(artifact_dir)
    assert fresh_task._fitted_num_classes == 2
    after = fresh_task.predict(loaded_model, ds)
    assert after.score_col == "score"
    np.testing.assert_array_equal(before.frame["prediction"], after.frame["prediction"])
    np.testing.assert_allclose(before.frame["score"], after.frame["score"])

    # Legacy artifact without text-meta.json still decodes (N, 1) binary outputs accurately.
    (artifact_dir / "text-meta.json").unlink()
    legacy_task = _EightClassConfiguredTextTask()
    legacy_model = legacy_task.load_model(artifact_dir)
    legacy_preds = legacy_task.predict(legacy_model, ds)
    assert legacy_preds.score_col == "score"
    np.testing.assert_array_equal(before.frame["prediction"], legacy_preds.frame["prediction"])
    np.testing.assert_allclose(before.frame["score"], legacy_preds.frame["score"])


def test_text_classifier_keras_fit_save_load_predict_roundtrip(tmp_path: Path) -> None:
    pytest.importorskip("tensorflow")

    ds = _binary_text_dataset()
    cfg = TaskConfig(epochs=2, batch_size=8, val_split=0.2, test_split=0.2, seed=11)

    trainer = _EightClassConfiguredTextTask()
    model = trainer.build_model(ds, cfg)
    model, metrics = trainer.fit(model, ds, cfg)
    assert trainer._fitted_num_classes == 2
    assert metrics["num_classes"] == 2.0
    before = trainer.predict(model, ds)
    assert before.score_col == "score"
    assert "score" in before.frame.columns
    assert "confidence" not in before.frame.columns

    artifact_dir = tmp_path / "keras_text_artifact"
    artifact_dir.mkdir()
    trainer.save_model(model, artifact_dir)
    assert (artifact_dir / "text-meta.json").is_file()

    fresh_task = _EightClassConfiguredTextTask()
    loaded = fresh_task.load_model(artifact_dir)
    assert fresh_task._fitted_num_classes == 2
    after = fresh_task.predict(loaded, ds)
    assert after.score_col == "score"
    np.testing.assert_array_equal(before.frame["prediction"], after.frame["prediction"])
    np.testing.assert_allclose(before.frame["score"], after.frame["score"], rtol=1e-5, atol=1e-6)
