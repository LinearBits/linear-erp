"""``linear-ml-erp`` command-line interface.

Examples::

    linear-ml-erp list
    linear-ml-erp info forecasting.demand_forecast
    linear-ml-erp train forecasting.demand_forecast --epochs 5
    linear-ml-erp score forecasting.demand_forecast
    linear-ml-erp train-all
    linear-ml-erp register-models
    linear-ml-erp score forecasting.demand_forecast
    linear-ml-erp monitor customer.churn
    linear-ml-erp export vision.produce_recognition --fmt tfjs
    linear-ml-erp serve --port 8093
    linear-ml-erp ui
    linear-ml-erp label init
"""

from __future__ import annotations

from typing import Any

import typer
from rich.console import Console
from rich.table import Table

from linearml_erp import __version__

app = typer.Typer(add_completion=False, help="LinearBits TensorFlow ML backend.")
console = Console()


@app.command("list")
def list_tasks() -> None:
    """List all registered tasks grouped by domain."""
    from linearml_erp.core.registry_tasks import all_tasks, by_domain

    registry = all_tasks()
    table = Table(title=f"linear-ml-erp tasks ({len(registry)})")
    table.add_column("domain", style="cyan")
    table.add_column("task", style="green")
    table.add_column("archetype", style="magenta")
    table.add_column("writes to", style="yellow")
    for domain, names in by_domain().items():
        for name in names:
            t = registry[name]()
            table.add_row(domain, name, type(t).__mro__[1].__name__, t.output_target)
    console.print(table)


@app.command()
def info(task: str) -> None:
    """Show details for one task."""
    from linearml_erp.core.registry_tasks import get_task

    console.print_json(data=get_task(task).info())


@app.command()
def train(
    task: str,
    tenant: str | None = typer.Option(None, help="tenant_id scope"),
    company: str | None = typer.Option(None, help="company_id scope"),
    epochs: int | None = typer.Option(None),
    batch_size: int | None = typer.Option(None),
    estimator: str | None = typer.Option(
        None,
        "--estimator",
        help="CPU model-zoo variation or 'auto' for holdout-based champion selection",
    ),
    cpu_threads: int = typer.Option(1, "--cpu-threads", min=1),
    promote_scaffold: bool = typer.Option(
        False,
        "--promote-scaffold",
        help="Explicitly allow a scaffold task candidate to pass the maturity gate",
    ),
    hpo: bool = typer.Option(False, "--hpo", help="Optuna search (see HPO_TASKS)"),
    hpo_trials: int = typer.Option(8, "--hpo-trials"),
    hpo_final_test_split: float = typer.Option(
        0.1,
        "--hpo-final-test-split",
        min=0.01,
        max=0.5,
        help="Untouched final test fraction used only after HPO selects parameters",
    ),
) -> None:
    """Train one task."""
    if hpo:
        from linearml_erp.hpo import run_hpo

        hpo_result = run_hpo(
            task,
            tenant=tenant,
            company=company,
            n_trials=hpo_trials,
            final_test_split=hpo_final_test_split,
        )
        console.print(f"[green]trained+hpo[/green] {task}", hpo_result)
        return

    from linearml_erp.core.registry_tasks import get_task
    from linearml_erp.core.tenancy import TenantCtx

    overrides: dict[str, Any] = {
        k: v
        for k, v in {
            "epochs": epochs,
            "batch_size": batch_size,
            "estimator": estimator,
            "cpu_threads": cpu_threads,
        }.items()
        if v is not None
    }
    result = get_task(task).run_training(
        TenantCtx.resolve(tenant, company),
        promote_scaffold=promote_scaffold,
        **overrides,
    )
    state = "promoted" if result.promoted else "candidate-only"
    console.print(f"[green]trained[/green] {task} ({state})", result.metrics)


@app.command()
def score(
    task: str,
    tenant: str | None = typer.Option(None),
    company: str | None = typer.Option(None),
    write: bool = typer.Option(True, help="write predictions back"),
    limit: int = typer.Option(10, help="rows to preview"),
) -> None:
    """Score one task (batch predict + write back)."""
    from linearml_erp.core.registry_tasks import get_task
    from linearml_erp.core.tenancy import TenantCtx

    preds = get_task(task).run_scoring(TenantCtx.resolve(tenant, company), write=write)
    console.print(f"[green]scored[/green] {task}: {len(preds.frame)} rows")
    console.print(preds.head(limit).to_string())


@app.command()
def monitor(
    task: str,
    tenant: str | None = typer.Option(None),
    company: str | None = typer.Option(None),
) -> None:
    """Drift report: training reference vs current data (Evidently)."""
    from linearml_erp.core import monitoring
    from linearml_erp.core.registry_tasks import get_task
    from linearml_erp.core.tenancy import TenantCtx

    summary = monitoring.drift_for_task(get_task(task), TenantCtx.resolve(tenant, company))
    console.print_json(data=summary)


@app.command()
def export(
    task: str,
    fmt: str = typer.Option("tflite", help="tflite | tfjs"),
) -> None:
    """Export a trained vision model for on-device inference (TFLite / TF.js)."""
    from linearml_erp.core.registry_tasks import get_task
    from linearml_erp.core.task_types import VisionClassifierTask

    if fmt not in ("tflite", "tfjs"):
        raise typer.BadParameter("choose tflite or tfjs", param_hint="--fmt")
    t = get_task(task)
    if not isinstance(t, VisionClassifierTask):
        console.print(f"[red]{task} is not a vision task (no on-device export)[/red]")
        raise typer.Exit(1)
    out = t.export_tfjs() if fmt == "tfjs" else t.export_tflite()
    console.print(f"[green]exported[/green] {task} -> {out}")


@app.command("train-all")
def train_all(
    tenant: str | None = typer.Option(None),
    company: str | None = typer.Option(None),
    epochs: int | None = typer.Option(None),
    all_tasks_flag: bool = typer.Option(
        False,
        "--all",
        help="Train every registered task (default: the mature ones only)",
    ),
) -> None:
    """Train the mature tasks by default; use --all for every task."""
    from linearml_erp.core.maturity import MATURE_TASKS
    from linearml_erp.core.registry_tasks import all_tasks, get_task
    from linearml_erp.core.tenancy import TenantCtx

    ctx = TenantCtx.resolve(tenant, company)
    overrides: dict[str, Any] = {"epochs": epochs} if epochs else {}
    names = list(all_tasks()) if all_tasks_flag else [n for n in MATURE_TASKS if n in all_tasks()]
    ok, failed = 0, 0
    for name in names:
        try:
            get_task(name).run_training(ctx, **overrides)
            console.print(f"[green]ok[/green] {name}")
            ok += 1
        except Exception as exc:
            console.print(f"[red]fail[/red] {name}: {exc}")
            failed += 1
    console.print(f"done: {ok} ok, {failed} failed (mature_only={not all_tasks_flag})")
    if failed:
        raise typer.Exit(1)


@app.command("register-models")
def register_models(
    all_tasks_flag: bool = typer.Option(
        False,
        "--all",
        help="Consider every registered task (default: mature cohort only)",
    ),
    tenant: str | None = typer.Option(None, help="tenant_id model scope"),
    company: str | None = typer.Option(None, help="company_id model scope"),
) -> None:
    """Catalog each task's published artifact in the MLflow Model Registry."""
    from linearml_core.tracking import register_local_artifact

    from linearml_erp.core import registry
    from linearml_erp.core.maturity import MATURE_TASKS
    from linearml_erp.core.registry_tasks import all_tasks, get_task
    from linearml_erp.core.tenancy import TenantCtx

    ctx = TenantCtx.resolve(tenant, company)
    artifact_scope = ctx.artifact_scope
    names = list(all_tasks()) if all_tasks_flag else [n for n in MATURE_TASKS if n in all_tasks()]
    registered, skipped, failed = 0, 0, 0
    for name in names:
        version_dir = registry.latest_dir(name, scope=artifact_scope)
        if version_dir is None:
            console.print(f"[yellow]skip[/yellow] {name}: no published artifact")
            skipped += 1
            continue
        model = registry.registered_model_name(name, scope=artifact_scope)
        version = register_local_artifact(
            model,
            version_dir,
            tags={
                "service": "erp",
                "task": name,
                "domain": get_task(name).domain,
                "tenant": ctx.slug,
                "artifact_scope": artifact_scope or "global",
                "imported": "true",
            },
        )
        if version:
            console.print(f"[green]ok[/green] {model} v{version} ({version_dir.name})")
            registered += 1
        else:
            console.print(f"[red]fail[/red] {name}: registry unavailable")
            failed += 1
    console.print(f"done: {registered} registered, {skipped} skipped, {failed} failed")
    if failed:
        raise typer.Exit(1)


@app.command()
def serve(
    # Containers set the address by environment; a --host/--port flag still wins.
    host: str = typer.Option("127.0.0.1", envvar="LINEAR_ML_HOST"),
    port: int = typer.Option(8093, envvar="PORT"),
    reload: bool = False,
) -> None:
    """Run the FastAPI serving app (loopback by default; override for containers)."""
    import uvicorn
    from linearml_core.auth import is_production

    from linearml_erp.core.config import get_settings
    from linearml_erp.core.logging import configure_logging

    configure_logging()
    settings = get_settings()
    uvicorn.run(
        "linearml_erp.api.app:create_app",
        host=host,
        port=port,
        reload=reload,
        factory=True,
        log_level=settings.log_level.lower(),
        timeout_graceful_shutdown=20,
        log_config=None if is_production(settings.environment) else uvicorn.config.LOGGING_CONFIG,
    )


@app.command()
def ui() -> None:
    """Launch the Streamlit ops console."""
    import subprocess
    from pathlib import Path

    app_path = Path(__file__).parent / "ui" / "app.py"
    subprocess.run(["streamlit", "run", str(app_path)], check=False)


@app.command()
def label(action: str = typer.Argument("init", help="init | sync")) -> None:
    """Label Studio helpers (init projects / sync exports)."""
    from linearml_erp.labeling import cli as label_cli

    label_cli(action)


@app.command()
def version() -> None:
    """Print version."""
    console.print(f"linear-ml-erp {__version__}")


if __name__ == "__main__":
    app()
