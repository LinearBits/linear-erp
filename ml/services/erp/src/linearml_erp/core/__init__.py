"""Shared foundation for every ML task.

Import-time is intentionally light: TensorFlow is only imported lazily inside
model-building / training functions, so the registry, CLI and API can run
(e.g. list tasks, serve metadata) without the heavy ML stack installed.
"""

from linearml_erp.core.config import Settings, get_settings
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig, TrainResult
from linearml_erp.core.tenancy import TenantCtx

__all__ = [
    "Dataset",
    "Predictions",
    "Settings",
    "TaskConfig",
    "TenantCtx",
    "TrainResult",
    "get_settings",
]
