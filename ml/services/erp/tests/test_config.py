"""Settings parse nested env vars with the LINEAR_ML_ prefix."""

from __future__ import annotations

import pytest

from linearml_erp.core.config import Settings
from linearml_erp.core.db import ensure_ml_schema


def test_nested_env(monkeypatch) -> None:
    monkeypatch.setenv("LINEAR_ML_DB__URL", "postgresql+psycopg://x/y")
    monkeypatch.setenv("LINEAR_ML_MLFLOW__EXPERIMENT", "exp-test")
    monkeypatch.setenv("LINEAR_ML_USE_SYNTHETIC", "false")
    s = Settings(_env_file=None)
    assert s.db.url == "postgresql+psycopg://x/y"
    assert s.db.ml_schema == "erp"
    assert s.mlflow.experiment == "exp-test"
    assert s.use_synthetic is False


@pytest.mark.parametrize(
    "bad_schema",
    ['ml"; DROP TABLE users; --', "1bad", "BadCase", "", "a" * 64, "ml schema"],
)
def test_ml_schema_rejects_unsafe_identifiers(monkeypatch, bad_schema: str) -> None:
    monkeypatch.setenv("LINEAR_ML_DB__ML_SCHEMA", bad_schema)
    with pytest.raises(ValueError, match="invalid Postgres schema identifier"):
        Settings(_env_file=None)


def test_ensure_ml_schema_rejects_unsafe_override() -> None:
    with pytest.raises(ValueError, match="invalid Postgres schema identifier"):
        ensure_ml_schema('evil"; SELECT 1; --')
