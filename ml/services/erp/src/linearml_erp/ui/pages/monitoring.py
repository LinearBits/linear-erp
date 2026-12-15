"""Monitoring — data drift across trained tasks (Evidently)."""

from __future__ import annotations

import streamlit as st

from linearml_erp.core import monitoring
from linearml_erp.core.registry_tasks import get_task
from linearml_erp.core.tenancy import TenantCtx
from linearml_erp.ui import lib
from linearml_erp.ui.components import render_evidently_html, tenant_company_inputs


def render() -> None:
    st.title("📉 Monitoring — data drift")
    st.caption("Compare a task's training reference sample against fresh ERP data.")

    trained = sorted(name for name, ok in lib.trained_map().items() if ok)
    if not trained:
        st.info("No trained models yet. Train tasks in **Task Detail** first.")
        return

    name = st.selectbox("Trained task", trained)
    tenant, company = tenant_company_inputs("mon")
    ctx = TenantCtx.resolve(tenant, company)

    if st.button("Compute drift", type="primary"):
        with st.spinner("Computing…"):
            summary = monitoring.drift_for_task(get_task(name), ctx)

        if "error" in summary:
            st.warning(summary["error"])
            return

        left, right = st.columns(2)
        left.metric("Drifted columns", summary.get("n_drifted", "—"))
        share = summary.get("share_drifted")
        right.metric("Share drifted", f"{share:.0%}" if isinstance(share, (int, float)) else "—")
        st.json({k: v for k, v in summary.items() if k != "html"})
        render_evidently_html(summary.get("html"))
