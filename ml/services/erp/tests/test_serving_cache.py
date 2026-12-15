"""Unit tests for Predictor bounded LRU cache, per-key load locks, and scoped invalidation."""

from __future__ import annotations

import threading
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from types import SimpleNamespace

import pytest

from linearml_erp.core import serving
from linearml_erp.core.serving import Predictor
from linearml_erp.core.tenancy import TenantCtx


def _fake_task(load_fn):
    return SimpleNamespace(load_model=load_fn)


def test_predictor_lru_evicts_least_recently_used_entry(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    loads: list[tuple[str, str | None]] = []

    def latest_dir(name: str, *, scope: str | None = None) -> Path:
        d = tmp_path / name / (scope or "global") / "v1"
        d.mkdir(parents=True, exist_ok=True)
        return d

    def get_task(name: str):
        return _fake_task(lambda vdir: loads.append((name, vdir.parent.name)) or f"m:{name}:{vdir}")

    monkeypatch.setattr(serving.registry, "latest_dir", latest_dir)
    monkeypatch.setattr(serving, "get_task", get_task)

    p = Predictor(max_models=2)
    ctx_a = TenantCtx(tenant_id="t-a", company_id="c-1")
    ctx_b = TenantCtx(tenant_id="t-b", company_id="c-1")
    ctx_c = TenantCtx(tenant_id="t-c", company_id="c-1")

    p._load("customer.churn", ctx_a)
    p._load("customer.churn", ctx_b)
    # Touch ctx_a so ctx_b becomes least-recently-used.
    p._load("customer.churn", ctx_a)
    p._load("customer.churn", ctx_c)

    assert len(p._cache) == 2
    assert ("customer.churn", ctx_a.artifact_scope) in p._cache
    assert ("customer.churn", ctx_c.artifact_scope) in p._cache
    assert ("customer.churn", ctx_b.artifact_scope) not in p._cache
    assert p._key_locks == {}


def test_predictor_per_key_locks_allow_parallel_loads_and_dedupe_same_key(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    slow_started = threading.Event()
    release_slow = threading.Event()
    load_counts: dict[str, int] = {}
    count_lock = threading.Lock()

    def latest_dir(name: str, *, scope: str | None = None) -> Path:
        d = tmp_path / name / (scope or "global") / "v1"
        d.mkdir(parents=True, exist_ok=True)
        return d

    def get_task(name: str):
        def _load(vdir: Path):
            key = f"{name}:{vdir.parent.name}"
            with count_lock:
                load_counts[key] = load_counts.get(key, 0) + 1
            if name == "slow.task":
                slow_started.set()
                assert release_slow.wait(timeout=5)
            return f"model:{key}"

        return _fake_task(_load)

    monkeypatch.setattr(serving.registry, "latest_dir", latest_dir)
    monkeypatch.setattr(serving, "get_task", get_task)

    p = Predictor(max_models=8)
    ctx_1 = TenantCtx(tenant_id="t-1", company_id="c-1")
    ctx_2 = TenantCtx(tenant_id="t-2", company_id="c-1")

    with ThreadPoolExecutor(max_workers=3) as pool:
        f_slow_1 = pool.submit(p._load, "slow.task", ctx_1)
        assert slow_started.wait(timeout=5)

        # A second thread loading the SAME (task, scope) waits for the first load (no duplicate load).
        f_slow_2 = pool.submit(p._load, "slow.task", ctx_1)

        # Meanwhile, a DIFFERENT (task, scope) MUST load immediately without blocking on global lock.
        fast_loaded = p._load("fast.task", ctx_2)
        assert fast_loaded.model.startswith("model:fast.task:")

        release_slow.set()
        res1 = f_slow_1.result(timeout=5)
        res2 = f_slow_2.result(timeout=5)
        assert res1 is res2

    assert load_counts[f"slow.task:{ctx_1.artifact_scope}"] == 1
    assert load_counts[f"fast.task:{ctx_2.artifact_scope}"] == 1
    assert p._key_locks == {}


def test_predictor_scoped_invalidation_preserves_other_tenants(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    def latest_dir(name: str, *, scope: str | None = None) -> Path:
        d = tmp_path / name / (scope or "global") / "v1"
        d.mkdir(parents=True, exist_ok=True)
        return d

    monkeypatch.setattr(serving.registry, "latest_dir", latest_dir)
    monkeypatch.setattr(serving, "get_task", lambda name: _fake_task(lambda _v: f"m:{name}"))

    p = Predictor(max_models=8)
    ctx_a = TenantCtx(tenant_id="t-a", company_id="c-1")
    ctx_b = TenantCtx(tenant_id="t-b", company_id="c-1")

    p._load("customer.churn", ctx_a)
    p._load("customer.churn", ctx_b)

    p.invalidate("customer.churn", scope=ctx_a.artifact_scope)
    assert ("customer.churn", ctx_a.artifact_scope) not in p._cache
    assert ("customer.churn", ctx_b.artifact_scope) in p._cache

    # Unscoped invalidate still clears every scope for that task.
    p.invalidate("customer.churn")
    assert not any(k[0] == "customer.churn" for k in p._cache)
