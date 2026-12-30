"""Regression tests for tenant-scoped vision directories and path-traversal safety."""

from __future__ import annotations

from pathlib import Path

import pandas as pd
import pytest

from linearml_erp.core import data_access, vision_files
from linearml_erp.core.task_types import VisionClassifierTask
from linearml_erp.core.tenancy import TenantCtx


class _DummyVisionTask(VisionClassifierTask):
    name = "tests.vision_scoping"


def test_vision_dirs_are_scoped_per_tenant_and_company() -> None:
    ctx_a = TenantCtx(tenant_id="tenant-a", company_id="company-1")
    ctx_b = TenantCtx(tenant_id="tenant-b", company_id="company-1")
    ctx_global = TenantCtx(tenant_id=None, company_id=None)

    task_a = _DummyVisionTask()
    task_b = _DummyVisionTask()
    task_g = _DummyVisionTask()

    task_a.prepare_data(ctx_a)
    task_b.prepare_data(ctx_b)
    task_g.prepare_data(ctx_global)

    assert ctx_a.artifact_scope is not None
    assert ctx_b.artifact_scope is not None
    assert ctx_a.artifact_scope in task_a.labeled_dir.parts
    assert ctx_a.artifact_scope in task_a.infer_dir.parts
    assert ctx_b.artifact_scope in task_b.labeled_dir.parts
    assert ctx_b.artifact_scope in task_b.infer_dir.parts
    assert task_a.labeled_dir != task_b.labeled_dir
    assert task_a.infer_dir != task_b.infer_dir
    assert "scopes" not in task_g.labeled_dir.parts
    assert "scopes" not in task_g.infer_dir.parts

    # Images placed in Tenant A's labeled_dir must never be visible to Tenant B.
    (task_a.labeled_dir / "class0").mkdir(parents=True, exist_ok=True)
    (task_a.labeled_dir / "class0" / "sample.png").write_bytes(b"png")

    task_a.prepare_data(ctx_a)
    assert data_access.last_data_source() == "labeled_images"
    task_b.prepare_data(ctx_b)
    assert data_access.last_data_source() == "synthetic"


def test_infer_image_paths_accepts_relative_paths_within_infer_dir(tmp_path: Path) -> None:
    infer_dir = tmp_path / "infer"
    (infer_dir / "batch1").mkdir(parents=True)
    img = infer_dir / "batch1" / "apple.png"
    img.write_bytes(b"png")
    non_img = infer_dir / "batch1" / "notes.txt"
    non_img.write_text("hi")

    frame = pd.DataFrame(
        {"image_path": ["batch1/apple.png", "batch1/notes.txt", "batch1/missing.png"]}
    )
    paths = vision_files.infer_image_paths(frame, infer_dir)
    assert paths == [img.resolve()]


@pytest.mark.parametrize(
    "bad_path",
    [
        "/etc/passwd",
        "/tmp/outside.png",  # noqa: S108 - literal path-traversal rejection fixture
        "../outside.png",
        "sub/../../outside.png",
        "..\\outside.png",
        "bad\x00.png",
        "",
    ],
)
def test_infer_image_paths_rejects_absolute_and_traversal_paths(
    tmp_path: Path, bad_path: str
) -> None:
    infer_dir = tmp_path / "infer"
    infer_dir.mkdir()
    outside = tmp_path / "outside.png"
    outside.write_bytes(b"secret")

    frame = pd.DataFrame({"image_path": [bad_path]})
    with pytest.raises(ValueError):
        vision_files.infer_image_paths(frame, infer_dir)


def test_infer_image_paths_rejects_absolute_existing_file_and_escaping_symlink(
    tmp_path: Path,
) -> None:
    infer_dir = tmp_path / "infer"
    infer_dir.mkdir()
    outside = tmp_path / "secret.png"
    outside.write_bytes(b"secret")
    escape_link = infer_dir / "escape.png"
    escape_link.symlink_to(outside)

    with pytest.raises(ValueError):
        vision_files.infer_image_paths(pd.DataFrame({"image_path": [str(outside)]}), infer_dir)

    with pytest.raises(ValueError):
        vision_files.infer_image_paths(pd.DataFrame({"image_path": ["escape.png"]}), infer_dir)

    # Directory scan fallback must also skip escaping symlinks while keeping in-root files.
    valid = infer_dir / "good.png"
    valid.write_bytes(b"ok")
    assert vision_files.infer_image_paths(pd.DataFrame({"index": []}), infer_dir) == [
        valid.resolve()
    ]


def test_has_images_ignores_escaping_symlinks(tmp_path: Path) -> None:
    labeled_dir = tmp_path / "labeled"
    labeled_dir.mkdir()
    outside = tmp_path / "secret.png"
    outside.write_bytes(b"secret")
    (labeled_dir / "escape.png").symlink_to(outside)
    assert vision_files.has_images(labeled_dir) is False
