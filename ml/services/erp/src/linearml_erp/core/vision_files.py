"""Image files a vision task trains on and scores."""

from __future__ import annotations

from pathlib import Path

import pandas as pd

from linearml_erp.core.config import get_settings

IMAGE_EXTENSIONS = frozenset({".jpg", ".jpeg", ".png", ".bmp", ".gif"})
_VALID_SCOPE_CHARS = frozenset("abcdefghijklmnopqrstuvwxyz0123456789-")


def _validate_scope(scope: str | None) -> str | None:
    if scope is None:
        return None
    if not scope or any(ch not in _VALID_SCOPE_CHARS for ch in scope):
        raise ValueError("artifact scope must contain only lowercase letters, digits, and hyphens")
    return scope


def task_dir(kind: str, task_name: str, scope: str | None = None) -> Path:
    """Resolve a vision data directory (``labeled`` or ``infer``) scoped by tenant."""
    if kind not in {"labeled", "infer"}:
        raise ValueError(f"invalid vision directory kind: {kind!r}")
    root = get_settings().data_dir / kind / task_name
    checked = _validate_scope(scope)
    return root / "scopes" / checked if checked else root


def has_images(directory: Path) -> bool:
    """Whether ``directory`` holds any image file within its root, at any depth."""
    if not directory.is_dir():
        return False
    allowed_root = directory.resolve()
    for path in directory.rglob("*"):
        if path.suffix.lower() not in IMAGE_EXTENSIONS:
            continue
        resolved = path.resolve()
        if resolved.is_relative_to(allowed_root) and resolved.is_file():
            return True
    return False


def _resolve_safe_image_path(raw: object, allowed_root: Path) -> Path:
    if raw is None or (isinstance(raw, float) and pd.isna(raw)):
        raise ValueError("image_path must be a non-empty relative path")
    raw_str = str(raw).strip()
    if not raw_str or "\x00" in raw_str:
        raise ValueError("image_path must be a non-empty relative path")
    if "\\" in raw_str:
        raise ValueError(f"image_path must not contain backslashes: {raw_str!r}")
    candidate = Path(raw_str)
    if candidate.is_absolute() or candidate.anchor or ".." in candidate.parts:
        raise ValueError(
            f"image_path must be a relative path without '..' segments: {raw_str!r}"
        )
    resolved = (allowed_root / candidate).resolve()
    if not resolved.is_relative_to(allowed_root):
        raise ValueError(f"image_path escapes allowed inference directory: {raw_str!r}")
    return resolved


def infer_image_paths(frame: pd.DataFrame, infer_dir: Path) -> list[Path]:
    """Images to score: validated relative ``image_path`` entries, else ``infer_dir``."""
    allowed_root = infer_dir.resolve()
    if "image_path" in frame.columns and len(frame):
        resolved_paths = [
            _resolve_safe_image_path(raw, allowed_root) for raw in frame["image_path"].tolist()
        ]
        return [
            p for p in resolved_paths if p.is_file() and p.suffix.lower() in IMAGE_EXTENSIONS
        ]
    if infer_dir.is_dir():
        found: list[Path] = []
        for path in infer_dir.rglob("*"):
            if path.suffix.lower() not in IMAGE_EXTENSIONS:
                continue
            resolved = path.resolve()
            if resolved.is_relative_to(allowed_root) and resolved.is_file():
                found.append(resolved)
        return sorted(found)
    return []
