"""Local model versioning + metadata.

Each training run writes a timestamped version dir under
``data/artifacts/<task>/<version>/`` and updates a ``latest`` pointer. Archetypes
serialize/deserialize their own model into that dir (Keras SavedModel, joblib,
etc.). MLflow logs the same dir as run artifacts and catalogs it as a version of
``erp.<task>`` in the Model Registry (best-effort, via RunHandle). Scoring always
loads from this filesystem store, never from the registry.
"""

from __future__ import annotations

import json
import os
from datetime import UTC, datetime
from pathlib import Path
from typing import Any
from uuid import uuid4

from linearml_erp.core.config import get_settings

_LATEST = "latest.txt"
_META = "metadata.json"
_STAGING_SUFFIX = ".staging"

REGISTRY_PREFIX = "erp"
_SCOPES_DIR = "scopes"


def _validate_scope(scope: str | None) -> str | None:
    if scope is None:
        return None
    if not scope or any(
        character not in "abcdefghijklmnopqrstuvwxyz0123456789-" for character in scope
    ):
        raise ValueError("artifact scope must contain only lowercase letters, digits, and hyphens")
    return scope


def registered_model_name(task_name: str, *, scope: str | None = None) -> str:
    """MLflow name for a global task or an isolated tenant/company scope."""
    checked = _validate_scope(scope)
    base = f"{REGISTRY_PREFIX}.{task_name}"
    return f"{base}.{checked}" if checked else base


def artifact_root(task_name: str, *, scope: str | None = None) -> Path:
    """Task artifact directory: ``<data_dir>/artifacts/<task>/``."""
    root = get_settings().data_dir / "artifacts" / task_name
    checked = _validate_scope(scope)
    scoped_root = root / _SCOPES_DIR / checked if checked else root
    scoped_root.mkdir(parents=True, exist_ok=True)
    return scoped_root


def new_version_dir(task_name: str, *, scope: str | None = None) -> Path:
    version = f"{datetime.now(UTC).strftime('%Y%m%dT%H%M%S%f')}-{uuid4().hex[:8]}"
    d = artifact_root(task_name, scope=scope) / f".{version}{_STAGING_SUFFIX}"
    d.mkdir(parents=True, exist_ok=False)
    return d


def publish_version(task_name: str, version_dir: Path, *, scope: str | None = None) -> Path:
    """Publish a completed version without changing the production pointer."""
    root = artifact_root(task_name, scope=scope).resolve()
    candidate = version_dir.resolve()
    if candidate.parent != root or not candidate.is_dir():
        raise ValueError("version directory must be an existing direct child of the task root")
    if not (candidate / _META).is_file():
        raise ValueError("version metadata must exist before publication")

    if candidate.name.startswith(".") and candidate.name.endswith(_STAGING_SUFFIX):
        published_name = candidate.name[1 : -len(_STAGING_SUFFIX)]
        published = root / published_name
        candidate.replace(published)
    else:
        published = candidate

    return published


def set_latest(task_name: str, version_dir: Path, *, scope: str | None = None) -> Path:
    """Atomically publish a production-eligible version and move latest."""
    metadata = read_metadata(version_dir)
    if metadata.get("production_eligible") is False:
        raise ValueError("non-production model versions cannot become latest")
    if metadata.get("promoted") is False:
        raise ValueError("unpromoted model versions cannot become latest")

    published = publish_version(task_name, version_dir, scope=scope)
    root = artifact_root(task_name, scope=scope).resolve()

    pointer = root / _LATEST
    temporary = root / f".{_LATEST}.{uuid4().hex}.tmp"
    try:
        with temporary.open("w", encoding="utf-8") as handle:
            handle.write(published.name)
            handle.flush()
            os.fsync(handle.fileno())
        temporary.replace(pointer)
    finally:
        temporary.unlink(missing_ok=True)
    return published


def _published_versions(task_name: str, *, scope: str | None = None) -> list[Path]:
    return sorted(
        path
        for path in artifact_root(task_name, scope=scope).iterdir()
        if path.is_dir() and not path.name.startswith(".") and (path / _META).is_file()
    )


def _production_versions(task_name: str, *, scope: str | None = None) -> list[Path]:
    return [
        path
        for path in _published_versions(task_name, scope=scope)
        if read_metadata(path).get("production_eligible") is not False
        and read_metadata(path).get("promoted") is not False
    ]


def latest_dir(task_name: str, *, scope: str | None = None) -> Path | None:
    pointer = artifact_root(task_name, scope=scope) / _LATEST
    if pointer.exists():
        name = pointer.read_text(encoding="utf-8").strip()
        if name and Path(name).name == name and not name.startswith("."):
            selected = artifact_root(task_name, scope=scope) / name
            if (
                selected.is_dir()
                and read_metadata(selected).get("production_eligible") is not False
                and read_metadata(selected).get("promoted") is not False
            ):
                return selected
    versions = _production_versions(task_name, scope=scope)
    return versions[-1] if versions else None


def write_metadata(version_dir: Path, meta: dict[str, Any]) -> None:
    meta = {**meta, "created_at": datetime.now(UTC).isoformat()}
    destination = version_dir / _META
    temporary = version_dir / f".{_META}.{uuid4().hex}.tmp"
    try:
        with temporary.open("w", encoding="utf-8") as handle:
            json.dump(meta, handle, indent=2, default=str)
            handle.flush()
            os.fsync(handle.fileno())
        temporary.replace(destination)
    finally:
        temporary.unlink(missing_ok=True)


def read_metadata(version_dir: Path) -> dict[str, Any]:
    p = version_dir / _META
    return json.loads(p.read_text(encoding="utf-8")) if p.exists() else {}


def list_versions(task_name: str, *, scope: str | None = None) -> list[str]:
    return [path.name for path in _published_versions(task_name, scope=scope)]
