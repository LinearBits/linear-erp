"""Synthetic publication guards and distinct scoring-data contracts."""

from __future__ import annotations

from contextlib import contextmanager
from pathlib import Path
from types import SimpleNamespace
from typing import Any

import pandas as pd
import pytest

from linearml_erp.core import data_access, registry, serving, tracking, writeback
from linearml_erp.core.base_task import BaseTask, ModelNotTrained
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx
from linearml_erp.tasks.customer.churn import Churn
from linearml_erp.tasks.recommendations.reorder_timing import ReorderTiming


class _Run:
    run_id = "run-test"

    def __init__(self) -> None:
        self.params: dict[str, Any] = {}
        self.tags: dict[str, Any] = {}
        self.registered: list[str] = []

    def log_params(self, params: dict[str, Any]) -> None:
        self.params.update(params)

    def set_tags(self, tags: dict[str, Any]) -> None:
        self.tags.update(tags)

    def log_metrics(self, metrics: dict[str, float]) -> None:
        pass

    def log_artifacts(self, local_dir: str) -> None:
        pass

    def register_model(self, name: str, **_: Any) -> None:
        self.registered.append(name)


class _TinyTask(BaseTask):
    name = "tests.synthetic_guard"
    domain = "tests"
    spec = FeatureSpec(id_cols=["row_id"], numeric=["x"], label="label")
    default_config = TaskConfig(epochs=1)

    def config(self, **overrides: Any) -> TaskConfig:
        return self.default_config.merged(**overrides)

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        frame = pd.DataFrame({"row_id": ["a", "b"], "x": [1.0, 2.0], "label": [0, 1]})
        return Dataset(frame=frame, spec=self.spec)

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> dict[str, float]:
        return {"bias": 0.5}

    def fit(
        self, model: dict[str, float], ds: Dataset, cfg: TaskConfig
    ) -> tuple[dict[str, float], dict[str, float]]:
        return model, {"accuracy": 0.5}

    def predict(self, model: dict[str, float], ds: Dataset) -> Predictions:
        out = ds.frame[ds.spec.id_cols].copy()
        out["prediction"] = model["bias"]
        return Predictions(out, self.name, value_col="prediction")

    def save_model(self, model: dict[str, float], path: Path) -> None:
        (path / "model.txt").write_text(str(model["bias"]), encoding="utf-8")

    def load_model(self, path: Path) -> dict[str, float]:
        return {"bias": float((path / "model.txt").read_text(encoding="utf-8"))}


class _ScaffoldTask(_TinyTask):
    name = "vision.image_tagging"


@pytest.fixture
def safety_runtime(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> _Run:
    monkeypatch.setattr(registry, "get_settings", lambda: SimpleNamespace(data_dir=tmp_path))
    run = _Run()

    @contextmanager
    def fake_start_run(*_args: Any, **_kwargs: Any):
        yield run

    monkeypatch.setattr(tracking, "start_run", fake_start_run)
    return run


def test_synthetic_training_is_published_but_not_promoted(
    safety_runtime: _Run, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(data_access, "last_data_source", lambda: "synthetic")
    task = _TinyTask()
    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")

    result = task.run_training(ctx)
    version = Path(result.model_uri)
    metadata = registry.read_metadata(version)

    assert version.is_dir()
    assert registry.list_versions(task.name, scope=ctx.artifact_scope) == [version.name]
    assert registry.latest_dir(task.name, scope=ctx.artifact_scope) is None
    assert metadata["data_source"] == "synthetic"
    assert metadata["synthetic"] is True
    assert metadata["production_eligible"] is False
    assert metadata["synthetic_promotion_override"] is False
    assert safety_runtime.registered == []
    with pytest.raises(ValueError, match="non-production"):
        registry.set_latest(task.name, version, scope=ctx.artifact_scope)


def test_synthetic_overrides_are_explicit(
    safety_runtime: _Run, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(data_access, "last_data_source", lambda: "synthetic")
    writes: list[str] = []
    monkeypatch.setattr(
        writeback,
        "write",
        lambda task, *_args, **_kwargs: writes.append(task) or {"rows": 2},
    )
    task = _TinyTask()
    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")

    result = task.run_training(
        ctx,
        promote_synthetic=True,
    )

    assert registry.latest_dir(task.name, scope=ctx.artifact_scope) == Path(result.model_uri)
    assert registry.read_metadata(Path(result.model_uri))["synthetic_promotion_override"] is True
    assert safety_runtime.registered == [
        registry.registered_model_name(task.name, scope=ctx.artifact_scope)
    ]

    task.run_scoring(ctx, write=True)
    assert writes == []
    task.run_scoring(ctx, write=True, allow_synthetic_writeback=True)
    assert writes == [task.name]


def test_training_can_publish_without_promoting(
    safety_runtime: _Run, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(data_access, "last_data_source", lambda: "postgres")
    task = _TinyTask()
    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")

    result = task.run_training(ctx, promote=False)
    version = Path(result.model_uri)
    metadata = registry.read_metadata(version)

    assert version.is_dir()
    assert registry.latest_dir(task.name, scope=ctx.artifact_scope) is None
    assert metadata["production_eligible"] is True
    assert metadata["promotion_requested"] is False
    assert metadata["promoted"] is False
    assert safety_runtime.registered == []


def test_acceptance_and_test_gates_withhold_candidate(
    safety_runtime: _Run, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(data_access, "last_data_source", lambda: "postgres")
    task = _TinyTask()
    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")

    result = task.run_training(
        ctx,
        acceptance_min_metrics={"accuracy": 0.6},
        promotion_metric="accuracy",
        promotion_require_acceptance=True,
        promotion_require_test=True,
    )
    metadata = registry.read_metadata(Path(result.model_uri))

    assert result.promoted is False
    assert registry.latest_dir(task.name, scope=ctx.artifact_scope) is None
    assert metadata["promoted"] is False
    assert any("below minimum" in reason for reason in result.promotion["reasons"])
    assert any("test evaluation" in reason for reason in result.promotion["reasons"])


def test_incumbent_gate_is_scoped(safety_runtime: _Run, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(data_access, "last_data_source", lambda: "postgres")
    task = _TinyTask()
    tenant_a = TenantCtx(tenant_id="tenant-a", company_id="company-a")
    tenant_b = TenantCtx(tenant_id="tenant-b", company_id="company-b")
    policy = {
        "acceptance_min_metrics": {"accuracy": 0.4},
        "promotion_metric": "accuracy",
        "promotion_min_delta": 0.01,
    }

    incumbent = task.run_training(tenant_a, **policy)
    rejected = task.run_training(tenant_a, **policy)
    independent = task.run_training(tenant_b, **policy)

    assert incumbent.promoted is True
    assert rejected.promoted is False
    assert registry.latest_dir(task.name, scope=tenant_a.artifact_scope) == Path(
        incumbent.model_uri
    )
    assert independent.promoted is True
    assert independent.promotion["incumbent_model_uri"] is None


def test_scaffold_requires_recorded_explicit_override(
    safety_runtime: _Run, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(data_access, "last_data_source", lambda: "postgres")
    task = _ScaffoldTask()
    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")

    candidate = task.run_training(ctx)
    promoted = task.run_training(ctx, promote_scaffold=True)

    candidate_meta = registry.read_metadata(Path(candidate.model_uri))
    promoted_meta = registry.read_metadata(Path(promoted.model_uri))
    assert candidate.promoted is False
    assert candidate_meta["production_eligible"] is False
    assert candidate_meta["scaffold_promotion_override"] is False
    assert candidate.promotion["eligible"] is False
    assert any("scaffold task" in reason for reason in candidate.promotion["reasons"])
    assert promoted.promoted is True
    assert promoted_meta["production_eligible"] is True
    assert promoted_meta["scaffold_promotion_override"] is True


def test_default_scoring_hook_preserves_existing_tasks() -> None:
    task = _TinyTask()
    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")

    assert task.prepare_scoring_data(ctx).frame.equals(task.prepare_data(ctx).frame)


@pytest.mark.parametrize(
    "task,forbidden_label",
    [(Churn(), "churned"), (ReorderTiming(), "days_to_next")],
)
def test_temporal_tasks_use_current_unlabeled_scoring_views(
    task: Churn | ReorderTiming,
    forbidden_label: str,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    captured: dict[str, Any] = {}

    def fake_load(**kwargs: Any) -> pd.DataFrame:
        captured.update(kwargs)
        return pd.DataFrame()

    monkeypatch.setattr(data_access, "load_or_synthesize", fake_load)
    ds = task.prepare_scoring_data(TenantCtx(tenant_id="tenant-a", company_id="company-a"))

    assert ds.spec.label is None
    assert captured["kind"] == "none"
    assert captured["spec"].label is None
    assert captured["sql"] == task.scoring_sql
    assert "now()::date" in task.scoring_sql
    assert forbidden_label not in task.scoring_sql


def test_each_run_starts_with_no_recorded_source(safety_runtime: _Run) -> None:
    data_access.mark_data_source("synthetic")
    _TinyTask().run_training(TenantCtx(tenant_id=None, company_id=None), promote=False)
    assert safety_runtime.params["data_source"] == "unknown"


def test_vision_records_where_its_images_come_from(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    from linearml_erp.core.task_types import VisionClassifierTask

    class _Vision(VisionClassifierTask):
        name = "tests.vision"

    monkeypatch.setattr(_Vision, "labeled_dir", property(lambda _self: tmp_path / "labeled"))
    ctx = TenantCtx(tenant_id=None, company_id=None)
    _Vision().prepare_data(ctx)
    assert data_access.last_data_source() == "synthetic"
    (tmp_path / "labeled" / "cat").mkdir(parents=True)
    (tmp_path / "labeled" / "cat" / "a.png").write_bytes(b"")
    _Vision().prepare_data(ctx)
    assert data_access.last_data_source() == "labeled_images"
    _Vision().prepare_scoring_data(ctx)
    assert data_access.last_data_source() == "infer_images"


def test_a_model_of_an_older_definition_is_not_served_or_used_as_the_incumbent(
    safety_runtime: _Run, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(data_access, "last_data_source", lambda: "postgres")
    monkeypatch.setattr(
        _TinyTask,
        "default_config",
        TaskConfig(epochs=1, promotion_metric="accuracy", promotion_direction="maximize"),
    )
    ctx = TenantCtx(tenant_id="tenant-a", company_id="company-a")
    task = _TinyTask()
    monkeypatch.setattr(task, "fit", lambda model, ds, cfg: (model, {"accuracy": 0.99}))
    assert task.run_training(ctx).promoted

    class _Redefined(_TinyTask):
        definition_version = 2

    redefined = _Redefined()
    monkeypatch.setattr(serving, "get_task", lambda _name: redefined)
    with pytest.raises(ModelNotTrained, match="older definition"):
        redefined.run_scoring(ctx, write=False)
    with pytest.raises(ModelNotTrained, match="older definition"):
        serving.Predictor().predict(redefined.name, ctx)

    result = redefined.run_training(ctx)
    assert result.promoted
    assert result.promotion["incumbent_metric"] is None
    assert len(redefined.run_scoring(ctx, write=False).frame) == 2
