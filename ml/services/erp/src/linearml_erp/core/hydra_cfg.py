"""Wire the Hydra-style ``conf/task/<name>.yaml`` files into runtime configs.

The per-task YAML files are generated from each task's ``default_config`` but
were previously never read. This module loads them (via OmegaConf) and merges
them into a :class:`TaskConfig` so operators can tune hyper-parameters by
editing YAML without touching code.

Precedence (lowest to highest)::

    task.default_config  <  conf/task/<name>.yaml  <  explicit overrides (CLI/API)
"""

from __future__ import annotations

from functools import lru_cache
from pathlib import Path
from typing import Any

from omegaconf import OmegaConf

from linearml_erp.core.config import get_settings
from linearml_erp.core.logging import get_logger
from linearml_erp.core.schemas import TaskConfig

log = get_logger(__name__)

_TASKCONFIG_FIELDS = set(TaskConfig.model_fields)


def task_config_path(name: str) -> Path:
    return get_settings().conf_dir / "task" / f"{name}.yaml"


@lru_cache(maxsize=256)
def _load_yaml(path_str: str, _mtime: float) -> dict[str, Any]:
    # ``_mtime`` participates in the cache key so edits bust the cache.
    container = OmegaConf.to_container(OmegaConf.load(path_str), resolve=True)
    if isinstance(container, dict):
        return {str(k): v for k, v in container.items()}
    return {}


def load_task_config(name: str, default: TaskConfig) -> TaskConfig:
    """Merge ``conf/task/<name>.yaml`` over the task's code ``default_config``."""
    path = task_config_path(name)
    if not path.exists():
        return default
    try:
        raw = _load_yaml(str(path), path.stat().st_mtime)
    except Exception as exc:
        log.warning("conf.load_failed", task=name, path=str(path), error=str(exc))
        return default

    data = default.model_dump()
    params: dict[str, Any] = {**(data.get("params") or {}), **(raw.get("params") or {})}
    for key, value in raw.items():
        if key == "params":
            continue
        if key in _TASKCONFIG_FIELDS:
            data[key] = value
        else:
            params[key] = value  # unknown YAML keys are preserved in params
    data["params"] = params
    return TaskConfig(**data)
