"""Strict shared text-embedding adapter for ERP tasks."""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path
from typing import Any, cast

import numpy as np
from linearml_core.embeddings import (
    HASH_SPACE,
    PAD_TEXT_SPACE,
    EmbeddingSpace,
    Engine,
)

from linearml_erp.core.schemas import TaskConfig

_ARTIFACT_VERSION = 1
_ENGINES = frozenset({"sentence-transformers", "hashing"})
_DEFAULT_BATCH_SIZE = 32


@dataclass(slots=True)
class ERPTextEmbedder:
    """Encode in one declared space and persist its complete provenance."""

    space: EmbeddingSpace
    batch_size: int = _DEFAULT_BATCH_SIZE

    @classmethod
    def from_task_config(
        cls,
        cfg: TaskConfig,
        *,
        sentence_space: EmbeddingSpace = PAD_TEXT_SPACE,
    ) -> ERPTextEmbedder:
        engine = str(cfg.params.get("embedding_engine", "sentence-transformers"))
        batch_size = int(
            cfg.params.get("embedding_batch_size", min(cfg.batch_size, _DEFAULT_BATCH_SIZE))
        )
        return cls.for_engine(
            engine,
            sentence_space=sentence_space,
            batch_size=batch_size,
        )

    @classmethod
    def for_engine(
        cls,
        engine: str,
        *,
        sentence_space: EmbeddingSpace = PAD_TEXT_SPACE,
        batch_size: int = _DEFAULT_BATCH_SIZE,
    ) -> ERPTextEmbedder:
        if engine not in _ENGINES:
            choices = ", ".join(sorted(_ENGINES))
            raise ValueError(f"unsupported embedding_engine {engine!r}; expected one of {choices}")
        if batch_size < 1:
            raise ValueError("embedding batch_size must be positive")
        space = HASH_SPACE if engine == "hashing" else sentence_space
        if space.engine != engine:
            raise ValueError(
                f"embedding engine {engine!r} does not match space engine {space.engine!r}"
            )
        return cls(space=space, batch_size=batch_size)

    @property
    def engine(self) -> str:
        return self.space.engine

    @property
    def model_name(self) -> str:
        return self.space.id

    @property
    def space_id(self) -> str:
        return self.space.id

    @property
    def dim(self) -> int:
        return self.space.dim

    @property
    def revision(self) -> str | None:
        return self.space.revision

    @property
    def license_spdx(self) -> str | None:
        return self.space.license_spdx

    def encode(self, texts: list[str]) -> np.ndarray:
        if not texts:
            return np.empty((0, self.dim), dtype=np.float32)
        from linearml_core.embeddings import encode_texts

        return encode_texts(
            texts,
            space=self.space,
            batch_size=self.batch_size,
            engine=self.space.engine,
        )

    def prediction_metadata(self) -> dict[str, Any]:
        return {
            "embedding_model": self.space.id,
            "embedding_space": self.space.fingerprint,
            "embedding_revision": self.space.revision,
            "embedding_license_spdx": self.space.license_spdx,
            "embedding_dim": self.space.dim,
            "embedding_engine": self.space.engine,
        }

    def save(self, path: Path) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(self.artifact_metadata(), indent=2), encoding="utf-8")

    def artifact_metadata(self) -> dict[str, Any]:
        return {
            "artifact_version": _ARTIFACT_VERSION,
            "model_name": self.space.id,
            "space_id": self.space.id,
            "dim": self.space.dim,
            "engine": self.space.engine,
            "revision": self.space.revision,
            "license_spdx": self.space.license_spdx,
            "batch_size": self.batch_size,
        }

    @classmethod
    def load(
        cls,
        path: Path,
        *,
        sentence_space: EmbeddingSpace = PAD_TEXT_SPACE,
    ) -> ERPTextEmbedder:
        metadata = json.loads(path.read_text(encoding="utf-8"))
        if metadata.get("artifact_version") != _ARTIFACT_VERSION:
            raise ValueError("unsupported or unversioned embedding artifact")
        engine = str(metadata.get("engine") or "")
        if engine not in _ENGINES:
            raise ValueError(f"unsupported artifact embedding engine {engine!r}")
        expected = HASH_SPACE if engine == "hashing" else sentence_space
        stored = EmbeddingSpace(
            id=str(metadata.get("space_id") or ""),
            dim=int(metadata.get("dim") or 0),
            engine=cast(Engine, engine),
            revision=metadata.get("revision"),
            license_spdx=metadata.get("license_spdx"),
        )
        expected.assert_compatible(stored)
        if stored.engine != expected.engine:
            raise ValueError(
                f"artifact engine {stored.engine!r} does not match {expected.engine!r}"
            )
        if stored.license_spdx != expected.license_spdx:
            raise ValueError("artifact embedding license provenance does not match policy")
        if metadata.get("model_name") != expected.id:
            raise ValueError("artifact model name does not match its embedding space")
        return cls.for_engine(
            engine,
            sentence_space=sentence_space,
            batch_size=int(metadata.get("batch_size") or 0),
        )
