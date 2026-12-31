"""Low-latency inference for the FastAPI layer.

``run_scoring`` on :class:`BaseTask` reloads the model from disk on every call,
which is fine for batch jobs but wasteful for an online API. :class:`Predictor`
loads each task's latest model once and caches it (keyed on the on-disk version
directory) so repeated requests reuse the warm model. It also supports online
scoring of caller-supplied records (``predict_records``) for tasks where a
single row can be scored without a full ERP pull (e.g. payment fraud).
"""

from __future__ import annotations

import threading
from collections import OrderedDict
from collections.abc import Iterator
from contextlib import contextmanager
from dataclasses import dataclass
from typing import Any

import pandas as pd

from linearml_erp.core import registry
from linearml_erp.core.base_task import (
    BaseTask,
    ModelNotTrained,
    outdated_model_message,
    trained_on_current_definition,
)
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.logging import get_logger
from linearml_erp.core.registry_tasks import get_task
from linearml_erp.core.schemas import Dataset
from linearml_erp.core.tenancy import TenantCtx
from linearml_erp.core.validation import validate_frame

log = get_logger(__name__)

DEFAULT_MAX_CACHED_MODELS = 32
_ALL_SCOPES: Any = object()
_CacheKey = tuple[str, str | None]


@dataclass
class _Loaded:
    version: str
    model: Any
    task: BaseTask  # instance that ran load_model (may hold state, e.g. thresholds)


class Predictor:
    """Process-wide bounded LRU cache of warm models, isolated by task and tenant scope."""

    def __init__(self, *, max_models: int = DEFAULT_MAX_CACHED_MODELS) -> None:
        if max_models < 1:
            raise ValueError("max_models must be >= 1")
        self._max_models = max_models
        self._cache: OrderedDict[_CacheKey, _Loaded] = OrderedDict()
        # Guards only _cache and _key_locks metadata; never held across disk/TF model loads.
        self._lock = threading.Lock()
        self._key_locks: dict[_CacheKey, list[Any]] = {}

    @contextmanager
    def _key_load_lock(self, cache_key: _CacheKey) -> Iterator[None]:
        with self._lock:
            entry = self._key_locks.get(cache_key)
            if entry is None:
                entry = [threading.Lock(), 0]
                self._key_locks[cache_key] = entry
            entry[1] += 1
            key_lock: threading.Lock = entry[0]
        key_lock.acquire()
        try:
            yield
        finally:
            key_lock.release()
            with self._lock:
                cur = self._key_locks.get(cache_key)
                if cur is entry:
                    cur[1] -= 1
                    if cur[1] <= 0:
                        self._key_locks.pop(cache_key, None)

    def _load(self, name: str, ctx: TenantCtx | None = None) -> _Loaded:
        ctx = ctx or TenantCtx.resolve()
        scope = ctx.artifact_scope
        cache_key: _CacheKey = (name, scope)
        version_dir = registry.latest_dir(name, scope=scope)
        if version_dir is None:
            raise ModelNotTrained(
                f"No trained model for '{name}' in scope '{scope or 'global'}'. Train it first."
            )
        version = version_dir.name
        with self._lock:
            cached = self._cache.get(cache_key)
            if cached is not None and cached.version == version:
                self._cache.move_to_end(cache_key)
                return cached
        with self._key_load_lock(cache_key):
            with self._lock:
                cached = self._cache.get(cache_key)
                if cached is not None and cached.version == version:
                    self._cache.move_to_end(cache_key)
                    return cached
            task = get_task(name)
            if not trained_on_current_definition(task, version_dir):
                raise ModelNotTrained(outdated_model_message(name))
            if hasattr(task, "_artifact_scope"):
                task._artifact_scope = scope
            model = task.load_model(version_dir)
            loaded = _Loaded(version=version, model=model, task=task)
            with self._lock:
                self._cache[cache_key] = loaded
                self._cache.move_to_end(cache_key)
                while len(self._cache) > self._max_models:
                    self._cache.popitem(last=False)
            log.info("serving.loaded", task=name, version=version, artifact_scope=scope or "global")
            return loaded

    def predict(
        self, name: str, ctx: TenantCtx | None = None, limit: int = 50
    ) -> list[dict[str, Any]]:
        """Score the latest ERP data for a task using the warm model."""
        ctx = ctx or TenantCtx.resolve()
        loaded = self._load(name, ctx)
        ds = loaded.task.prepare_scoring_data(ctx)
        preds = loaded.task.predict(loaded.model, ds)
        return preds.frame.head(limit).to_dict(orient="records")

    def predict_records(
        self, name: str, records: list[dict[str, Any]], ctx: TenantCtx | None = None
    ) -> list[dict[str, Any]]:
        """Online scoring of caller-supplied feature rows (no ERP pull)."""
        if not records:
            return []
        ctx = ctx or TenantCtx.resolve()
        loaded = self._load(name, ctx)
        spec = getattr(loaded.task, "spec", None) or FeatureSpec()
        frame = pd.DataFrame(records)
        required = [*spec.id_cols, *spec.all_features()]
        missing = [col for col in dict.fromkeys(required) if col not in frame.columns]
        if missing:
            raise ValueError(f"Missing required columns for '{name}': {', '.join(missing)}")
        for col in spec.numeric:
            raw = frame[col]
            coerced = pd.to_numeric(raw, errors="coerce")
            if (raw.notna() & coerced.isna()).any() or raw.map(lambda v: isinstance(v, bool)).any():
                raise ValueError(f"Invalid numeric values in column '{col}' for '{name}'")
            frame[col] = coerced
        try:
            frame = validate_frame(frame, spec, strict=True)
        except Exception as exc:
            raise ValueError(f"Invalid feature records for '{name}': {exc}") from exc
        # ``kind`` is informational here — predict() keys off the spec/columns.
        ds = Dataset(frame=frame, spec=spec, kind="online")
        preds = loaded.task.predict(loaded.model, ds)
        return preds.frame.to_dict(orient="records")

    def warm(self, names: list[str] | None = None, ctx: TenantCtx | None = None) -> dict[str, str]:
        """Preload models (all trained tasks by default). Returns loaded versions."""
        from linearml_erp.core.registry_tasks import all_tasks

        loaded: dict[str, str] = {}
        for name in names or list(all_tasks()):
            try:
                loaded[name] = self._load(name, ctx).version
            except Exception as exc:  # not trained yet / load error
                log.info("serving.warm_skip", task=name, error=str(exc))
        return loaded

    def invalidate(self, name: str | None = None, *, scope: Any = _ALL_SCOPES) -> None:
        with self._lock:
            if name is None:
                if scope is _ALL_SCOPES:
                    self._cache.clear()
                else:
                    for key in [key for key in self._cache if key[1] == scope]:
                        self._cache.pop(key, None)
            elif scope is _ALL_SCOPES:
                for key in [key for key in self._cache if key[0] == name]:
                    self._cache.pop(key, None)
            else:
                self._cache.pop((name, scope), None)


# Module-level singleton reused by the API layer.
_PREDICTOR = Predictor()


def get_predictor() -> Predictor:
    return _PREDICTOR
