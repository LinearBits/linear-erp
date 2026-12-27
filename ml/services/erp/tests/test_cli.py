"""Command-line behaviour a schedule or a container relies on."""

from __future__ import annotations

from types import SimpleNamespace
from typing import Any

import pandas as pd
from typer.testing import CliRunner

from linearml_erp.cli import app
from linearml_erp.core import monitoring, registry
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset
from linearml_erp.core.tenancy import TenantCtx

runner = CliRunner()


def test_train_all_exits_nonzero_when_a_task_fails(monkeypatch: Any) -> None:
    def boom(_name: str) -> Any:
        raise RuntimeError("no rows")

    monkeypatch.setattr("linearml_erp.core.registry_tasks.get_task", boom)
    assert runner.invoke(app, ["train-all"]).exit_code == 1


def test_serve_host_flag_wins_over_the_environment(monkeypatch: Any) -> None:
    import uvicorn

    hosts: list[str] = []
    monkeypatch.setattr(uvicorn, "run", lambda *_a, **kw: hosts.append(kw["host"]))
    env = {"LINEAR_ML_HOST": "0.0.0.0"}
    assert runner.invoke(app, ["serve"], env=env).exit_code == 0
    assert runner.invoke(app, ["serve", "--host", "127.0.0.2"], env=env).exit_code == 0
    assert hosts == ["0.0.0.0", "127.0.0.2"]


def test_export_refuses_an_unknown_format() -> None:
    result = runner.invoke(app, ["export", "vision.image_tagging", "--fmt", "onnx"])
    assert result.exit_code == 2


def test_drift_compares_the_data_that_is_scored(monkeypatch: Any, tmp_path: Any) -> None:
    pd.DataFrame({"x": [0.0] * 10}).to_parquet(tmp_path / "reference.parquet")
    monkeypatch.setattr(registry, "latest_dir", lambda *_a, **_k: tmp_path)
    seen: list[pd.DataFrame] = []
    monkeypatch.setattr(
        monitoring, "drift_report", lambda _ref, cur, _out: seen.append(cur) or {"n_drifted": 0}
    )

    def scored(_ctx: TenantCtx) -> Dataset:
        return Dataset(
            frame=pd.DataFrame({"x": [9.0]}), spec=FeatureSpec(numeric=["x"]), kind="tabular"
        )

    def training(_ctx: TenantCtx) -> Dataset:
        raise AssertionError("training rows are months old for a task with a label horizon")

    task = SimpleNamespace(
        name="customer.churn", prepare_scoring_data=scored, prepare_data=training
    )
    monitoring.drift_for_task(task, TenantCtx())
    assert seen[0]["x"].tolist() == [9.0]
