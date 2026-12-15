"""Every registered task must ship a conf/task/<name>.yaml (one file per task)."""

from __future__ import annotations

from pathlib import Path

import yaml

from linearml_erp.core.registry_tasks import all_tasks

CONF_DIR = Path(__file__).resolve().parents[1] / "conf" / "task"
_REQUIRED_KEYS = {"epochs", "batch_size", "learning_rate", "val_split", "test_split", "seed"}


def test_conf_file_exists_for_every_task() -> None:
    names = set(all_tasks())
    files = {p.stem for p in CONF_DIR.glob("*.yaml")}
    missing = names - files
    assert not missing, f"missing conf files: {sorted(missing)}"


def test_conf_files_parse_and_have_required_keys() -> None:
    for name in all_tasks():
        data = yaml.safe_load((CONF_DIR / f"{name}.yaml").read_text(encoding="utf-8"))
        assert isinstance(data, dict), name
        assert set(data) >= _REQUIRED_KEYS, (name, sorted(_REQUIRED_KEYS - set(data)))
        assert isinstance(data["epochs"], int) and data["epochs"] > 0, name


def test_no_orphan_conf_files() -> None:
    """Task config files should all map to a registered task."""
    names = set(all_tasks())
    orphans = {p.stem for p in CONF_DIR.glob("*.yaml")} - names
    assert not orphans, f"orphan conf files: {sorted(orphans)}"
