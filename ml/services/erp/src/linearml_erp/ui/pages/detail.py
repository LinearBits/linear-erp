"""Task Detail — train, score, inspect versions/metrics, and check drift."""

from __future__ import annotations

import streamlit as st

from linearml_erp.core import monitoring, registry
from linearml_erp.core.config import get_settings
from linearml_erp.core.registry_tasks import all_tasks, get_task
from linearml_erp.core.tenancy import TenantCtx
from linearml_erp.ui import lib
from linearml_erp.ui.components import render_evidently_html, tenant_company_inputs


def render() -> None:
    st.title("🔧 Task detail")
    names = sorted(all_tasks())
    if not names:
        st.warning("No tasks registered.")
        return

    name = st.selectbox("Task", names)
    task = get_task(name)
    with st.expander("Task metadata", expanded=False):
        st.json(task.info())

    tenant, company = tenant_company_inputs("detail")
    ctx = TenantCtx.resolve(tenant, company)
    epochs = st.slider("epochs", 1, 50, int(task.default_config.epochs))

    c1, c2, c3 = st.columns(3)
    if c1.button("Train", type="primary", use_container_width=True):
        with st.spinner("Training…"):
            try:
                result = task.run_training(ctx, epochs=epochs)
                st.success(f"Trained · run {result.run_id} · {result.n_rows} rows")
                st.json(result.metrics)
            except Exception as exc:
                st.error(f"Training failed: {exc}")

    if c2.button("Score (preview)", use_container_width=True):
        with st.spinner("Scoring…"):
            try:
                preds = task.run_scoring(ctx, write=False)
                st.caption(f"{len(preds.frame)} rows (not written)")
                st.dataframe(preds.frame.head(50), use_container_width=True, hide_index=True)
            except Exception as exc:
                st.error(f"Scoring failed: {exc}")

    if c3.button("Check drift", use_container_width=True):
        with st.spinner("Computing drift…"):
            summary = monitoring.drift_for_task(task, ctx)
        st.json({k: v for k, v in summary.items() if k != "html"})
        render_evidently_html(summary.get("html"))

    versions = registry.list_versions(name)
    st.divider()
    st.subheader("Model versions")
    if versions:
        st.write(versions)
        st.json(lib.latest_metrics(name))
    else:
        st.info("Not trained yet — click **Train** above.")

    st.link_button(
        "Open in MLflow", get_settings().ui.mlflow_url, help="Experiments, params & metrics"
    )
