"""Shared helpers for model archetype base classes."""

from __future__ import annotations

from importlib import import_module
from pathlib import Path
from typing import Any

import pandas as pd

from linearml_erp.core.schemas import Dataset, TaskConfig


def _save_keras(model: Any, path: Path) -> None:
    model.save(path / "model.keras")


def _load_keras(path: Path) -> Any:
    tf: Any = import_module("tensorflow")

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
