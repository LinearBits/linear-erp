"""MLflow experiment tracking, wrapped so training never fails if the tracking
server is down (it degrades to structured logs + local file store).

ERP keeps its own tracker (nested ``LINEAR_ML_MLFLOW__*`` settings + Hydra
tenancy). Catalog registration of filesystem artifacts is shared with the hub
via :func:`linearml_core.tracking.register_local_artifact` when callers need a
common champion alias.
"""

from __future__ import annotations

from collections.abc import Iterator
from contextlib import contextmanager, suppress
from typing import Any

# Shared catalog helpers (gradual shadow-core collapse).
from linearml_core.tracking import (  # noqa: F401
    CHAMPION_ALIAS,
    register_local_artifact,
    register_model_version,
)

from linearml_erp.core.config import get_settings
from linearml_erp.core.logging import get_logger

log = get_logger(__name__)
_initialized = False


def _scalarize(d: dict[str, Any]) -> dict[str, Any]:
    out: dict[str, Any] = {}
    for k, v in d.items():
        out[k] = v if isinstance(v, (int, float, str, bool)) else str(v)
    return out


def init_mlflow() -> None:
    """Configure MLflow; only latch success so failures can retry next call."""
    global _initialized
    if _initialized:
        return
    try:
        import mlflow

        s = get_settings().mlflow
        try:
            mlflow.set_tracking_uri(s.tracking_uri)
            mlflow.set_experiment(s.experiment)
        except Exception:
            data_dir = get_settings().data_dir.resolve()
            data_dir.mkdir(parents=True, exist_ok=True)
            local = f"sqlite:///{data_dir / 'mlflow.db'}"
            mlflow.set_tracking_uri(local)
            mlflow.set_experiment(s.experiment)
            log.warning("mlflow.local_fallback", uri=local)
        _initialized = True
    except Exception as exc:
        log.warning("mlflow.unavailable", error=str(exc))
        # Leave uninitialized so a later call can retry after deps recover.


class RunHandle:
    """Thin wrapper over an MLflow run; every method is best-effort."""

    def __init__(self, run: Any = None):
        self._run = run

    @property
    def run_id(self) -> str | None:
        try:
            return self._run.info.run_id if self._run else None
        except Exception:
            return None

    def log_params(self, params: dict[str, Any]) -> None:
        log.info("run.params", **_scalarize(params))
        try:
            import mlflow

            if self._run:
                mlflow.log_params(_scalarize(params))
        except Exception as exc:
            log.debug("tracking.mlflow.log_params_skipped", error=str(exc))

    def log_metrics(self, metrics: dict[str, float], step: int | None = None) -> None:
        numeric = {
            k: float(v)
            for k, v in metrics.items()
            if isinstance(v, (int, float)) and not isinstance(v, bool)
        }
        log.info("run.metrics", **{k: metrics[k] for k in metrics})
        try:
            import mlflow

            if self._run and numeric:
                mlflow.log_metrics(numeric, step=step)
        except Exception as exc:
            log.debug("tracking.mlflow.log_metrics_skipped", error=str(exc))

    def log_artifacts(self, local_dir: str) -> None:
        try:
            import mlflow

            if self._run:
                mlflow.log_artifacts(local_dir)
        except Exception as exc:
            log.debug("tracking.mlflow.log_artifacts_skipped", error=str(exc))

    def set_tags(self, tags: dict[str, Any]) -> None:
        try:
            import mlflow

            if self._run:
                mlflow.set_tags(_scalarize(tags))
        except Exception as exc:
            log.debug("tracking.mlflow.set_tags_skipped", error=str(exc))

    def register_model(
        self,
        name: str,
        *,
        alias: str = "champion",
        tags: dict[str, Any] | None = None,
    ) -> str | None:
        """Catalog this run's artifacts as a Model Registry version of ``name``.

        Delegates to :mod:`linearml_core.tracking` so both trackers share one
        registry implementation. Call after :meth:`log_artifacts`.
        """
        run_id = self.run_id
        if run_id is None:
            return None

        version = register_model_version(run_id, name, alias=alias, tags=tags)
        if version:
            log.info("model.registered", model=name, version=version, alias=alias)
        return version


@contextmanager
def start_run(task_name: str, tags: dict[str, Any] | None = None) -> Iterator[RunHandle]:
    init_mlflow()
    handle = RunHandle(None)
    run_cm = None
    try:
        import mlflow

        run_cm = mlflow.start_run(run_name=task_name)
        handle = RunHandle(run_cm.__enter__())
        if tags:
            handle.set_tags(tags)
    except Exception as exc:
        log.warning("mlflow.run_degraded", task=task_name, error=str(exc))
        run_cm = None

    try:
        yield handle
    except BaseException as exc:
        if run_cm is not None:
            with suppress(Exception):
                run_cm.__exit__(type(exc), exc, exc.__traceback__)
            run_cm = None
        raise
    finally:
        if run_cm is not None:
            with suppress(Exception):
                run_cm.__exit__(None, None, None)
