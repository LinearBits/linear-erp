"""Task registry + auto-discovery.

Concrete tasks decorate their class with ``@register``. ``all_tasks`` imports
every module under ``linearml_erp.tasks`` so the registry is fully populated for
the CLI, API, pipelines and UI.
"""

from __future__ import annotations

import importlib
import pkgutil

from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.logging import get_logger

log = get_logger(__name__)

_REGISTRY: dict[str, type[BaseTask]] = {}
_discovered = False


def register(cls: type[BaseTask]) -> type[BaseTask]:
    """Class decorator to register a task under its ``name``."""
    if cls.name in _REGISTRY and _REGISTRY[cls.name] is not cls:
        log.warning("task.duplicate", name=cls.name)
    _REGISTRY[cls.name] = cls
    return cls


def _discover() -> None:
    global _discovered
    if _discovered:
        return
    import linearml_erp.tasks as tasks_pkg

    for mod in pkgutil.walk_packages(tasks_pkg.__path__, tasks_pkg.__name__ + "."):
        try:
            importlib.import_module(mod.name)
        except Exception as exc:
            log.warning("task.import_failed", module=mod.name, error=str(exc))
    _discovered = True


def all_tasks() -> dict[str, type[BaseTask]]:
    _discover()
    return dict(_REGISTRY)


def get_task(name: str) -> BaseTask:
    _discover()
    if name not in _REGISTRY:
        raise KeyError(f"Unknown task '{name}'. Known: {', '.join(sorted(_REGISTRY))}")
    return _REGISTRY[name]()


def list_names() -> list[str]:
    return sorted(all_tasks())


def by_domain() -> dict[str, list[str]]:
    groups: dict[str, list[str]] = {}
    for name, cls in all_tasks().items():
        groups.setdefault(cls.domain, []).append(name)
    return {d: sorted(v) for d, v in sorted(groups.items())}
