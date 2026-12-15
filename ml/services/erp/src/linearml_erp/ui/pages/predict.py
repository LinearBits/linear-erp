"""Predict — score the latest ERP data or your own rows on demand."""

from __future__ import annotations

import json

import pandas as pd
import plotly.express as px
import streamlit as st

from linearml_erp.core.registry_tasks import all_tasks
from linearml_erp.core.serving import get_predictor
from linearml_erp.core.tenancy import TenantCtx
from linearml_erp.ui.components import tenant_company_inputs


def _show(rows: list[dict]) -> None:
    if not rows:
        st.info("No predictions returned.")
        return
    df = pd.DataFrame(rows)
    st.dataframe(df, use_container_width=True, hide_index=True)
    numeric = df.select_dtypes("number")
    if not numeric.empty:
        col = str(numeric.columns[0])
        st.plotly_chart(
            px.histogram(df, x=col, title=f"{col} distribution"), use_container_width=True
        )
    st.download_button(
        "Download CSV",
        df.to_csv(index=False).encode("utf-8"),
        file_name="predictions.csv",
        mime="text/csv",
    )


def render() -> None:
    st.title("⚡ Predict")
    st.caption("Uses each task's latest trained model. Train it first in Task Detail.")

    predictor = get_predictor()
    names = sorted(all_tasks())
    if not names:
        st.warning("No tasks registered.")
        return

    name = st.selectbox("Task", names)
    tenant, company = tenant_company_inputs("predict")
    ctx = TenantCtx.resolve(tenant, company)

    mode = st.radio("Input", ["Latest ERP data", "Paste rows (JSON)"], horizontal=True)
    if mode == "Latest ERP data":
        limit = int(st.number_input("Rows", min_value=1, max_value=1000, value=50))
        if st.button("Predict", type="primary"):
            with st.spinner("Scoring…"):
                try:
                    _show(predictor.predict(name, ctx, limit))
                except Exception as exc:
                    st.error(f"{exc}")
    else:
        raw = st.text_area("JSON records", value='[{"feature": 1.0}]', height=180)
        if st.button("Predict", type="primary"):
            try:
                records = json.loads(raw)
            except json.JSONDecodeError as exc:
                st.error(f"Invalid JSON: {exc}")
                return
            if not isinstance(records, list):
                st.error("JSON must be a list of record objects.")
                return
            with st.spinner("Scoring…"):
                try:
                    _show(predictor.predict_records(name, records, ctx))
                except Exception as exc:
                    st.error(f"{exc}")
