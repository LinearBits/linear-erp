"""Artifact publication is unique, atomic, and resilient to interrupted writes."""

from __future__ import annotations

from concurrent.futures import ThreadPoolExecutor
from types import SimpleNamespace

import pytest

from linearml_erp.core import registry
from linearml_erp.core.tenancy import TenantCtx


@pytest.fixture
def isolated_registry(tmp_path, monkeypatch: pytest.MonkeyPatch):
    monkeypatch.setattr(registry, "get_settings", lambda: SimpleNamespace(data_dir=tmp_path))
    return tmp_path


def test_staging_version_is_hidden_until_published(isolated_registry) -> None:
    staging = registry.new_version_dir("customer.churn")
    registry.write_metadata(staging, {"metrics": {"f1": 0.9}})

    assert staging.name.startswith(".")
    assert registry.list_versions("customer.churn") == []
    assert registry.latest_dir("customer.churn") is None

    published = registry.set_latest("customer.churn", staging)

    assert not staging.exists()
    assert published.is_dir()
    assert registry.latest_dir("customer.churn") == published
    assert registry.read_metadata(published)["metrics"] == {"f1": 0.9}


def test_interrupted_staging_directory_is_never_served(isolated_registry) -> None:
    complete = registry.new_version_dir("forecasting.demand_forecast")
    (complete / "model.bin").write_bytes(b"complete")
    registry.write_metadata(complete, {"production_eligible": True})
    published = registry.set_latest("forecasting.demand_forecast", complete)

    interrupted = registry.new_version_dir("forecasting.demand_forecast")
    (interrupted / "model.bin").write_bytes(b"partial")

    assert registry.latest_dir("forecasting.demand_forecast") == published
    assert registry.list_versions("forecasting.demand_forecast") == [published.name]


def test_eligible_but_unpromoted_version_is_never_served(isolated_registry) -> None:
    task = "customer.hpo_trial"
    candidate = registry.new_version_dir(task)
    registry.write_metadata(
        candidate,
        {"task": task, "production_eligible": True, "promoted": False},
    )
    published = registry.publish_version(task, candidate)

    assert registry.latest_dir(task) is None
    with pytest.raises(ValueError, match="unpromoted"):
        registry.set_latest(task, published)


def test_concurrent_publication_never_collides_or_corrupts_metadata(isolated_registry) -> None:
    task = "anomaly.payment_fraud"

    def publish(index: int) -> str:
        staging = registry.new_version_dir(task)
        registry.write_metadata(staging, {"index": index})
        return registry.set_latest(task, staging).name

    with ThreadPoolExecutor(max_workers=8) as pool:
        names = list(pool.map(publish, range(32)))

    assert len(set(names)) == 32
    assert registry.list_versions(task) == sorted(names)
    assert registry.latest_dir(task) is not None
    assert {
        registry.read_metadata(registry.artifact_root(task) / name)["index"] for name in names
    } == set(range(32))


def test_set_latest_rejects_paths_outside_task_root(isolated_registry, tmp_path) -> None:
    outside = tmp_path / "outside"
    outside.mkdir()

    with pytest.raises(ValueError, match="direct child"):
        registry.set_latest("people.attrition", outside)


def test_tenant_scopes_have_independent_latest_models(isolated_registry) -> None:
    task = "customer.churn"
    scope_a = "scope-aaaaaaaaaaaaaaaaaaaaaaaa"
    scope_b = "scope-bbbbbbbbbbbbbbbbbbbbbbbb"

    version_a = registry.new_version_dir(task, scope=scope_a)
    registry.write_metadata(version_a, {"tenant": "a", "production_eligible": True})
    published_a = registry.set_latest(task, version_a, scope=scope_a)

    version_b = registry.new_version_dir(task, scope=scope_b)
    registry.write_metadata(version_b, {"tenant": "b", "production_eligible": True})
    published_b = registry.set_latest(task, version_b, scope=scope_b)

    assert registry.latest_dir(task, scope=scope_a) == published_a
    assert registry.latest_dir(task, scope=scope_b) == published_b
    assert registry.latest_dir(task) is None
    assert registry.registered_model_name(task, scope=scope_a).endswith(scope_a)


@pytest.mark.parametrize("scope", ["../escape", "UPPER", "spaces are bad"])
def test_artifact_scope_rejects_unsafe_paths(isolated_registry, scope: str) -> None:
    with pytest.raises(ValueError, match="artifact scope"):
        registry.artifact_root("customer.churn", scope=scope)


def test_tenant_context_scope_is_stable_opaque_and_company_specific() -> None:
    first = TenantCtx(tenant_id="tenant-a", company_id="company-a").artifact_scope
    same = TenantCtx(tenant_id="tenant-a", company_id="company-a").artifact_scope
    other = TenantCtx(tenant_id="tenant-a", company_id="company-b").artifact_scope
    assert first == same
    assert first != other
    assert first is not None and first.startswith("scope-") and len(first) == 30
    assert TenantCtx().artifact_scope is None
