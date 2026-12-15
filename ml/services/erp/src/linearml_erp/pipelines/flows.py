"""Prefect flows to train, score and monitor ERP tasks on a schedule.

By default nightly train covers ``MATURE_TASKS`` only (SQL-validated top-8).
Pass ``mature_only=False`` to train every registered task.
"""

from __future__ import annotations

from collections.abc import Callable, Sequence
from typing import Any

from linearml_erp.core import monitoring
from linearml_erp.core.logging import get_logger
from linearml_erp.core.maturity import MATURE_TASKS
from linearml_erp.core.registry_tasks import all_tasks, get_task
from linearml_erp.core.tenancy import TenantCtx

log = get_logger(__name__)

try:
    from prefect import flow, task
except Exception:

    def task(fn: Callable | None = None, **_: Any) -> Any:
        def wrap(f: Callable) -> Callable:
            return f

        return wrap(fn) if fn else wrap

    def flow(fn: Callable | None = None, **_: Any) -> Any:
        def wrap(f: Callable) -> Callable:
            return f

        return wrap(fn) if fn else wrap


def _selected_tasks(mature_only: bool, tasks: Sequence[str] | None) -> list[str]:
    if tasks:
        return list(tasks)
    if mature_only:
        return [name for name in MATURE_TASKS if name in all_tasks()]
    return list(all_tasks())


@task(name="train-task", retries=1)
def train_task(
    name: str, tenant: str | None = None, company: str | None = None, **overrides: Any
) -> str:
    get_task(name).run_training(TenantCtx.resolve(tenant, company), **overrides)
    return name


@task(name="score-task")
def score_task(name: str, tenant: str | None = None, company: str | None = None) -> int:
    preds = get_task(name).run_scoring(TenantCtx.resolve(tenant, company), write=True)
    return len(preds.frame)


@task(name="monitor-task")
def monitor_task(
    name: str, tenant: str | None = None, company: str | None = None
) -> dict[str, Any]:
    return monitoring.drift_for_task(get_task(name), TenantCtx.resolve(tenant, company))


def _raise_if_any_failed(results: dict[str, Any], *, action: str) -> None:
    """Collect every failure, then fail the Prefect run so the schedule is red."""
    failures = {
        name: value
        for name, value in results.items()
        if isinstance(value, str) and value.startswith("fail:")
    }
    if failures:
        detail = "; ".join(f"{name}: {msg}" for name, msg in failures.items())
        raise RuntimeError(f"{action} failed for {len(failures)} task(s): {detail}")


@flow(name="train-all")
def train_all_flow(
    tenant: str | None = None,
    company: str | None = None,
    epochs: int | None = None,
    mature_only: bool = True,
    tasks: list[str] | None = None,
) -> dict[str, str]:
    overrides = {"epochs": epochs} if epochs else {}
    results: dict[str, str] = {}
    for name in _selected_tasks(mature_only, tasks):
        try:
            train_task(name, tenant, company, **overrides)
            results[name] = "ok"
        except Exception as exc:
            log.warning("flow.train_failed", task=name, error=str(exc))
            results[name] = f"fail: {exc}"
    _raise_if_any_failed(results, action="train-all")
    return results


@flow(name="score-all")
def score_all_flow(
    tenant: str | None = None,
    company: str | None = None,
    mature_only: bool = True,
    tasks: list[str] | None = None,
) -> dict[str, Any]:
    results: dict[str, Any] = {}
    for name in _selected_tasks(mature_only, tasks):
        try:
            results[name] = score_task(name, tenant, company)
        except Exception as exc:
            log.warning("flow.score_failed", task=name, error=str(exc))
            results[name] = f"fail: {exc}"
    _raise_if_any_failed(results, action="score-all")
    return results


@flow(name="monitor-all")
def monitor_all_flow(
    tenant: str | None = None,
    company: str | None = None,
    mature_only: bool = True,
    tasks: list[str] | None = None,
) -> dict[str, Any]:
    results: dict[str, Any] = {}
    for name in _selected_tasks(mature_only, tasks):
        try:
            results[name] = monitor_task(name, tenant, company)
        except Exception as exc:
            log.warning("flow.monitor_failed", task=name, error=str(exc))
            results[name] = f"fail: {exc}"
    _raise_if_any_failed(results, action="monitor-all")
    return results


def serve() -> None:
    """Serve scheduled deployments (nightly mature train, hourly score, daily monitor)."""
    from prefect import serve as prefect_serve

    prefect_serve(
        train_all_flow.to_deployment(
            name="nightly-train",
            cron="0 2 * * *",
            parameters={"mature_only": True},
        ),
        score_all_flow.to_deployment(
            name="hourly-score",
            cron="0 * * * *",
            parameters={"mature_only": True},
        ),
        monitor_all_flow.to_deployment(
            name="daily-monitor",
            cron="30 2 * * *",
            parameters={"mature_only": True},
        ),
    )


if __name__ == "__main__":
    serve()
