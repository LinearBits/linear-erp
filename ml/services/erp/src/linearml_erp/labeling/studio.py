"""Label Studio client helpers (create projects, export annotations).

Uses ``label-studio-sdk`` when installed and configured; otherwise it degrades
to writing the label configs to disk so they can be imported manually.
"""

from __future__ import annotations

from pathlib import Path

from linearml_erp.core.config import get_settings
from linearml_erp.core.logging import get_logger
from linearml_erp.labeling.projects import PROJECTS, LabelingProject

log = get_logger(__name__)


def _client():
    settings = get_settings().labeling
    from label_studio_sdk import Client

    client = Client(url=settings.url, api_key=settings.api_key)
    client.check_connection()
    return client


def export_dir(task: str) -> Path:
    d = get_settings().data_dir / "labeled" / task
    d.mkdir(parents=True, exist_ok=True)
    return d


def init_projects() -> list[str]:
    """Create a Label Studio project per configured task (or dump configs)."""
    created: list[str] = []
    try:
        client = _client()
        for p in PROJECTS:
            client.start_project(title=f"linear-ml · {p.title}", label_config=p.label_config)
            created.append(p.task)
        log.info("labeling.projects_created", count=len(created))
    except Exception as exc:
        log.warning("labeling.offline_dump", error=str(exc))
        for p in PROJECTS:
            cfg = export_dir(p.task) / "label_config.xml"
            cfg.write_text(p.label_config, encoding="utf-8")
            created.append(p.task)
    return created


def sync_exports() -> dict[str, int]:
    """Export completed annotations into ``data/labeled/<task>/``."""
    counts: dict[str, int] = {}
    try:
        client = _client()
        for project in client.get_projects():
            task = project.title.replace("linear-ml · ", "")
            match: LabelingProject | None = next((p for p in PROJECTS if p.title == task), None)
            if not match:
                continue
            exported = project.export_tasks(export_type="JSON")
            out = export_dir(match.task) / "annotations.json"
            import json

            out.write_text(json.dumps(exported), encoding="utf-8")
            counts[match.task] = len(exported)
        log.info("labeling.synced", **counts)
    except Exception as exc:
        log.warning("labeling.sync_unavailable", error=str(exc))
    return counts
