"""Strict shared-space behavior for ``people.resume_matching``."""

from __future__ import annotations

import json

import numpy as np
import pandas as pd
import pytest
from linearml_core.embeddings import HASH_SPACE, PAD_TEXT_SPACE

from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.tasks.people.resume_matching import (
    HASH_NAME,
    MINILM_DIM,
    MINILM_NAME,
    ResumeMatching,
)


def _dataset(task: ResumeMatching) -> Dataset:
    frame = pd.DataFrame(
        {
            "document_id": ["r1", "j1"],
            "doc_type": ["resume", "job"],
            "content": ["Python engineer built APIs", "Backend Python developer"],
        }
    )
    return Dataset(frame=frame, spec=task.spec, kind="text")


def test_resume_matching_persists_pinned_minilm_provenance(monkeypatch, tmp_path) -> None:
    task = ResumeMatching()
    ds = _dataset(task)
    seen_spaces = []

    def fake_encode(texts, *, space, **_kwargs):
        seen_spaces.append(space)
        return np.full((len(texts), space.dim), 0.25, dtype=np.float32)

    monkeypatch.setattr("linearml_core.embeddings.encode_texts", fake_encode)
    model = task.build_model(ds, TaskConfig(epochs=1, batch_size=8))
    model, metrics = task.fit(model, ds, TaskConfig(epochs=1))
    preds = task.predict(model, ds)

    assert task.dim == MINILM_DIM == PAD_TEXT_SPACE.dim == 384
    assert PAD_TEXT_SPACE.id == MINILM_NAME
    assert seen_spaces == [PAD_TEXT_SPACE, PAD_TEXT_SPACE]
    assert metrics["dim"] == float(MINILM_DIM)
    assert preds.frame["embedding_model"].iloc[0] == PAD_TEXT_SPACE.id
    assert preds.frame["embedding_space"].iloc[0] == PAD_TEXT_SPACE.fingerprint
    assert preds.frame["embedding_revision"].iloc[0] == PAD_TEXT_SPACE.revision
    assert preds.frame["embedding_license_spdx"].iloc[0] == PAD_TEXT_SPACE.license_spdx
    assert preds.frame["embedding_engine"].iloc[0] == "sentence-transformers"
    assert len(json.loads(preds.frame["embedding"].iloc[0])) == MINILM_DIM

    task.save_model(model, tmp_path / "model")
    metadata = json.loads((tmp_path / "model" / "minilm.json").read_text())
    assert metadata["revision"] == PAD_TEXT_SPACE.revision
    assert metadata["license_spdx"] == PAD_TEXT_SPACE.license_spdx
    loaded = task.load_model(tmp_path / "model")
    assert loaded.space == PAD_TEXT_SPACE
    assert loaded.batch_size == 8


def test_resume_matching_does_not_fallback_when_minilm_fails(monkeypatch) -> None:
    task = ResumeMatching()
    ds = _dataset(task)
    model = task.build_model(ds, TaskConfig(epochs=1))

    def unavailable(*_args, **_kwargs):
        raise RuntimeError("MiniLM unavailable")

    monkeypatch.setattr("linearml_core.embeddings.encode_texts", unavailable)
    with pytest.raises(RuntimeError, match="MiniLM unavailable"):
        task.predict(model, ds)
    assert model.engine == "sentence-transformers"
    assert model.space == PAD_TEXT_SPACE


def test_resume_matching_hashing_requires_explicit_engine(tmp_path) -> None:
    task = ResumeMatching()
    ds = _dataset(task)
    cfg = TaskConfig(epochs=1, params={"embedding_engine": "hashing"})
    model = task.build_model(ds, cfg)
    preds = task.predict(model, ds)

    assert HASH_SPACE.id == HASH_NAME
    assert model.space == HASH_SPACE
    assert preds.frame["embedding_engine"].iloc[0] == "hashing"
    assert preds.frame["embedding_model"].iloc[0] == HASH_SPACE.id
    assert preds.frame["embedding_space"].iloc[0] == HASH_SPACE.fingerprint
    assert MINILM_NAME not in preds.frame["embedding_model"].iloc[0]

    task.save_model(model, tmp_path / "model")
    assert task.load_model(tmp_path / "model").space == HASH_SPACE


def test_resume_matching_rejects_unknown_embedding_engine() -> None:
    task = ResumeMatching()
    with pytest.raises(ValueError, match="unsupported embedding_engine"):
        task.build_model(
            _dataset(task),
            TaskConfig(params={"embedding_engine": "automatic"}),
        )


def test_resume_matching_rejects_tampered_model_revision(tmp_path) -> None:
    task = ResumeMatching()
    model = task.build_model(_dataset(task), TaskConfig())
    artifact = tmp_path / "model"
    task.save_model(model, artifact)
    metadata_path = artifact / "minilm.json"
    metadata = json.loads(metadata_path.read_text())
    metadata["revision"] = "0" * 40
    metadata_path.write_text(json.dumps(metadata))

    with pytest.raises(ValueError, match="incompatible embedding spaces"):
        task.load_model(artifact)
