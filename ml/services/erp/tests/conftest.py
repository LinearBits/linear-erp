"""Test config: isolate ERP artifacts and force synthetic data for ERP tests only."""

from __future__ import annotations

import os
from collections.abc import Iterator

import pytest


@pytest.fixture(scope="package", autouse=True)
def _isolated_erp_test_env(tmp_path_factory: pytest.TempPathFactory) -> Iterator[None]:
    """Scope ERP synthetic/env overrides to services/erp/tests without leaking globals."""
    from linearml_erp.core.config import get_settings

    tmp_dir = str(tmp_path_factory.mktemp("linearml_erp_test"))
    with pytest.MonkeyPatch.context() as mp:
        if "LINEAR_ML_USE_SYNTHETIC" not in os.environ:
            mp.setenv("LINEAR_ML_USE_SYNTHETIC", "true")
        if "LINEAR_ML_DATA_DIR" not in os.environ:
            mp.setenv("LINEAR_ML_DATA_DIR", tmp_dir)
        if "LINEAR_ML_MLFLOW__TRACKING_URI" not in os.environ:
            mp.setenv("LINEAR_ML_MLFLOW__TRACKING_URI", f"sqlite:///{tmp_dir}/mlflow.db")
        if "LINEAR_ML_DB__URL" not in os.environ:
            # Point at a definitely-unreachable DB so tests exercise the synthetic path.
            mp.setenv("LINEAR_ML_DB__URL", "postgresql+psycopg://localhost:5/nope")
        # Auth is opt-in per test; ignore a developer .env key for the suite.
        mp.setenv("LINEAR_ML_API__API_KEY", "")
        mp.setenv("LINEAR_ML_ENVIRONMENT", "development")
        get_settings.cache_clear()
        try:
            yield
        finally:
            get_settings.cache_clear()
