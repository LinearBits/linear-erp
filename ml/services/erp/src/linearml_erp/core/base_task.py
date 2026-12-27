"""The ``BaseTask`` contract shared by all 34 use-cases.

A task implements the modelling hooks (``prepare_data``, ``build_model``,
``fit``, ``predict``, ``save_model``, ``load_model``); the orchestration
(``run_training`` / ``run_scoring``) is concrete and identical for every task,
so the CLI, API, pipelines and UI treat them uniformly. Model archetypes in
``task_types.py`` implement the modelling hooks generically, leaving concrete
tasks to only declare their SQL + feature spec.
"""

from __future__ import annotations

from abc import ABC, abstractmethod
from pathlib import Path
from typing import Any, ClassVar

from linearml_erp.core import registry, tracking, writeback
from linearml_erp.core.logging import get_logger
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig, TrainResult
from linearml_erp.core.tenancy import TenantCtx

log = get_logger(__name__)


# Rows of the feature sample drift is measured against.
REFERENCE_ROWS = 2000


class ModelNotTrained(RuntimeError):
    """The task has no published model in the scope it was asked for."""


def trained_on_current_definition(task: Any, version_dir: Path) -> bool:
    """Whether a saved model learned the features and label the task has now."""
    saved = registry.read_metadata(version_dir).get("definition_version", 1)
    return saved == getattr(task, "definition_version", 1)


def outdated_model_message(name: str) -> str:
    return f"The trained model for '{name}' uses an older definition of the task. Train it again."


class BaseTask(ABC):
    # Identity (set by concrete tasks)
    name: ClassVar[str] = "base.task"
    domain: ClassVar[str] = "base"
    title: ClassVar[str] = "Base task"
    description: ClassVar[str] = ""
    output_target: ClassVar[str] = "erp.ml_predictions"
    default_config: ClassVar[TaskConfig] = TaskConfig()
    # Raise it when the features or the label change meaning: a model saved under
    # another version is neither served nor used as the incumbent to beat.
    definition_version: ClassVar[int] = 1

    # ----- modelling hooks (implemented by archetypes / concrete tasks) ----- #
    @abstractmethod
    def prepare_data(self, ctx: TenantCtx) -> Dataset: ...

    def prepare_scoring_data(self, ctx: TenantCtx) -> Dataset:
        """Prepare inference features; tasks may override training-only SQL."""
        return self.prepare_data(ctx)

    @abstractmethod
    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any: ...

    @abstractmethod
    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        """Train and return (fitted_model, metrics)."""

    @abstractmethod
    def predict(self, model: Any, ds: Dataset) -> Predictions: ...

    @abstractmethod
    def save_model(self, model: Any, path: Path) -> None: ...

    @abstractmethod
    def load_model(self, path: Path) -> Any: ...

    # --------------------------- orchestration ------------------------------ #
    def config(self, **overrides: Any) -> TaskConfig:
        from linearml_erp.core.hydra_cfg import load_task_config

        base = load_task_config(self.name, self.default_config)
        return base.merged(**overrides)

    def run_training(
        self,
        ctx: TenantCtx | None = None,
        *,
        promote_synthetic: bool = False,
        promote_scaffold: bool = False,
        promote: bool = True,
        **overrides: Any,
    ) -> TrainResult:
        ctx = ctx or TenantCtx.resolve()
        cfg = self.config(**overrides)
        artifact_scope = ctx.artifact_scope
        log.info("train.start", task=self.name, tenant=ctx.slug)
        from linearml_erp.core import data_access

        data_access.reset_data_source()
        ds = self.prepare_data(ctx)

        source = data_access.last_data_source()
        is_synthetic = source == "synthetic"
        from linearml_erp.core.maturity import SCAFFOLD_TASKS

        is_scaffold = self.name in SCAFFOLD_TASKS
        production_eligible = (not is_synthetic or promote_synthetic) and (
            not is_scaffold or promote_scaffold
        )
        if is_synthetic:
            log.warning("train.synthetic_data", task=self.name, tenant=ctx.slug)
        with tracking.start_run(self.name, tags={"domain": self.domain, "tenant": ctx.slug}) as run:
            run.log_params(
                {
                    **cfg.model_dump(),
                    "tenant": ctx.slug,
                    "data_source": source,
                    "artifact_scope": artifact_scope or "global",
                    "production_eligible": production_eligible,
                    "promotion_requested": promote,
                    "scaffold": is_scaffold,
                    "scaffold_promotion_override": is_scaffold and promote_scaffold,
                }
            )
            run.set_tags(
                {
                    "data_source": source,
                    "artifact_scope": artifact_scope or "global",
                    "production_eligible": production_eligible,
                    "synthetic_promotion_override": is_synthetic and promote_synthetic,
                    "scaffold": is_scaffold,
                    "scaffold_promotion_override": is_scaffold and promote_scaffold,
                    "promotion_requested": promote,
                }
            )
            model = self.build_model(ds, cfg)
            fitted, metrics = self.fit(model, ds, cfg)
            incumbent_dir = registry.latest_dir(self.name, scope=artifact_scope)
            if incumbent_dir and not trained_on_current_definition(self, incumbent_dir):
                incumbent_dir = None
            incumbent_metadata = (
                registry.read_metadata(incumbent_dir) if incumbent_dir is not None else None
            )
            from linearml_erp.core.promotion import evaluate_promotion

            promotion_decision = evaluate_promotion(
                metrics,
                cfg,
                incumbent_metadata=incumbent_metadata,
            )
            promotion_reasons = list(promotion_decision.reasons)
            if is_synthetic and not promote_synthetic:
                promotion_reasons.append("synthetic data requires an explicit promotion override")
            if is_scaffold and not promote_scaffold:
                promotion_reasons.append("scaffold task requires an explicit promotion override")
            promotion_eligible = production_eligible and promotion_decision.eligible
            promotion_allowed = promote and promotion_eligible
            promotion_metadata = {
                **promotion_decision.metadata(),
                "quality_eligible": promotion_decision.eligible,
                "eligible": promotion_eligible,
                "reasons": promotion_reasons,
                "requested": promote,
                "production_eligible": production_eligible,
                "scaffold": is_scaffold,
                "scaffold_promotion_override": is_scaffold and promote_scaffold,
                "incumbent_model_uri": str(incumbent_dir) if incumbent_dir else None,
                "acceptance_min_metrics": cfg.acceptance_min_metrics,
                "acceptance_max_metrics": cfg.acceptance_max_metrics,
                "metric": cfg.promotion_metric,
                "direction": cfg.promotion_direction,
                "min_delta": cfg.promotion_min_delta,
                "require_test": cfg.promotion_require_test,
            }
            run.set_tags(
                {
                    "promotion_eligible": promotion_eligible,
                    "promotion_reasons": "; ".join(promotion_reasons),
                    "promoted": promotion_allowed,
                }
            )
            version_dir = registry.new_version_dir(self.name, scope=artifact_scope)
            self.save_model(fitted, version_dir)
            registry.write_metadata(
                version_dir,
                {
                    "task": self.name,
                    "definition_version": self.definition_version,
                    "metrics": metrics,
                    "params": cfg.model_dump(),
                    "n_rows": len(ds),
                    "tenant": ctx.slug,
                    "tenant_id": ctx.tenant_id,
                    "company_id": ctx.company_id,
                    "artifact_scope": artifact_scope or "global",
                    "data_source": source,
                    "synthetic": is_synthetic,
                    "production_eligible": production_eligible,
                    "synthetic_promotion_override": is_synthetic and promote_synthetic,
                    "scaffold": is_scaffold,
                    "scaffold_promotion_override": is_scaffold and promote_scaffold,
                    "promotion_requested": promote,
                    "promoted": promotion_allowed,
                    "promotion": promotion_metadata,
                },
            )
            self._save_reference(ds, version_dir)
            self._save_score_baseline(fitted, ds, version_dir)
            version_dir = registry.publish_version(self.name, version_dir, scope=artifact_scope)
            if promotion_allowed:
                version_dir = registry.set_latest(self.name, version_dir, scope=artifact_scope)
            else:
                log.warning(
                    "train.promotion_withheld",
                    task=self.name,
                    tenant=ctx.slug,
                    data_source=source,
                    model_uri=str(version_dir),
                )
            run.log_metrics(metrics)
            run.log_artifacts(str(version_dir))
            if promotion_allowed:
                run.register_model(
                    registry.registered_model_name(self.name, scope=artifact_scope),
                    tags={
                        "service": "erp",
                        "task": self.name,
                        "domain": self.domain,
                        "tenant": ctx.slug,
                        "artifact_scope": artifact_scope or "global",
                        "local_path": str(version_dir),
                    },
                )
            log.info("train.done", task=self.name, **metrics)
            return TrainResult(
                task=self.name,
                metrics=metrics,
                run_id=run.run_id,
                model_uri=str(version_dir),
                params=cfg.model_dump(),
                n_rows=len(ds),
                promoted=promotion_allowed,
                promotion=promotion_metadata,
            )

    def run_scoring(
        self,
        ctx: TenantCtx | None = None,
        write: bool = True,
        *,
        allow_synthetic_writeback: bool = False,
    ) -> Predictions:
        ctx = ctx or TenantCtx.resolve()
        artifact_scope = ctx.artifact_scope
        version_dir = registry.latest_dir(self.name, scope=artifact_scope)
        if version_dir is None:
            raise ModelNotTrained(
                f"No trained model for '{self.name}' in scope "
                f"'{artifact_scope or 'global'}'. Train it first."
            )
        if not trained_on_current_definition(self, version_dir):
            raise ModelNotTrained(outdated_model_message(self.name))
        model = self.load_model(version_dir)
        from linearml_erp.core import data_access

        data_access.reset_data_source()
        ds = self.prepare_scoring_data(ctx)

        source = data_access.last_data_source()
        preds = self.predict(model, ds)
        if write and source == "synthetic" and not allow_synthetic_writeback:
            log.warning(
                "score.write_suppressed",
                task=self.name,
                tenant=ctx.slug,
                data_source=source,
            )
        elif write:
            dest = writeback.write(self.name, preds, ctx, self.output_target)
            log.info("score.written", task=self.name, **dest)
        self._maybe_monitor(ctx, preds)
        return preds

    def _maybe_monitor(
        self, ctx: TenantCtx, preds: Predictions | None = None
    ) -> dict[str, Any] | None:
        """Compute an Evidently drift report after scoring, when enabled."""
        from linearml_erp.core.config import get_settings

        if not get_settings().monitor_on_score:
            return None
        try:
            from linearml_erp.core import monitoring

            summary = monitoring.drift_for_task(self, ctx, preds=preds)
            numeric = {
                k: v
                for k, v in summary.items()
                if isinstance(v, (int, float, bool)) and k != "html"
            }
            # Explicit flag for operators / MLflow; False on failure or score drift.
            if "monitor_ok" not in numeric:
                numeric["monitor_ok"] = 1.0 if summary.get("monitor_ok", True) else 0.0
            else:
                numeric["monitor_ok"] = 1.0 if numeric["monitor_ok"] else 0.0
            with tracking.start_run(f"{self.name}.monitor", tags={"kind": "monitor"}) as run:
                if numeric:
                    run.log_metrics(numeric)
            log.info("score.drift", task=self.name, **numeric)
            return summary
        except Exception as exc:  # monitoring must never break scoring
            log.error("score.drift_failed", task=self.name, error=str(exc), monitor_ok=False)
            try:
                with tracking.start_run(f"{self.name}.monitor", tags={"kind": "monitor"}) as run:
                    run.log_metrics({"monitor_ok": 0.0})
            except Exception as track_exc:
                log.debug("score.drift_metric_log_skipped", task=self.name, error=str(track_exc))
            return {"monitor_ok": False, "error": str(exc)}

    def _save_reference(self, ds: Dataset, version_dir: Path) -> None:
        """Persist a feature sample so monitoring can compute drift later."""
        try:
            cols = [c for c in (ds.spec.numeric + ds.spec.categorical) if c in ds.frame.columns]
            if cols:
                from linearml_erp.core import monitoring

                sample = monitoring.baseline_sample(ds, rows=REFERENCE_ROWS)
                sample[cols].to_parquet(version_dir / "reference.parquet", index=False)
        except Exception as exc:
            log.warning("train.reference_skip", task=self.name, error=str(exc))

    def _save_score_baseline(self, model: Any, ds: Dataset, version_dir: Path) -> None:
        """Store prediction-mean baseline for score-drift checks at score time."""
        try:
            from linearml_erp.core import monitoring

            sample = Dataset(frame=monitoring.baseline_sample(ds), spec=ds.spec, kind=ds.kind)
            monitoring.write_score_baseline(version_dir, self.predict(model, sample))
        except Exception as exc:
            log.warning("train.score_baseline_skip", task=self.name, error=str(exc))

    def api_predict(self, ctx: TenantCtx, limit: int = 50) -> list[dict[str, Any]]:
        """Convenience for the FastAPI endpoint: score and return top rows."""
        preds = self.run_scoring(ctx, write=False)
        return preds.frame.head(limit).to_dict(orient="records")

    def info(self) -> dict[str, Any]:
        cfg = self.config()
        return {
            "name": self.name,
            "domain": self.domain,
            "title": self.title,
            "description": self.description,
            "output_target": self.output_target,
            "archetype": type(self).__mro__[1].__name__,
            "promotion": {
                "acceptance_min_metrics": cfg.acceptance_min_metrics,
                "acceptance_max_metrics": cfg.acceptance_max_metrics,
                "metric": cfg.promotion_metric,
                "direction": cfg.promotion_direction,
                "min_delta": cfg.promotion_min_delta,
                "require_test": cfg.promotion_require_test,
            },
        }
