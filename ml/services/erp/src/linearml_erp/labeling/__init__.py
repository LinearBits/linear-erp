"""Label Studio integration for tasks that need human labels."""

from __future__ import annotations

from linearml_erp.core.logging import get_logger
from linearml_erp.labeling.projects import PROJECTS, project_for
from linearml_erp.labeling.studio import init_projects, sync_exports

log = get_logger(__name__)

__all__ = ["PROJECTS", "cli", "init_projects", "project_for", "sync_exports"]


def cli(action: str = "init") -> None:
    """Entry point used by ``linear-ml-erp label <action>``."""
    if action == "init":
        created = init_projects()
        log.info("labeling.init.done", tasks=created)
    elif action == "sync":
        counts = sync_exports()
        log.info("labeling.sync.done", counts=counts)
    else:
        raise SystemExit(f"Unknown label action '{action}'. Use 'init' or 'sync'.")
