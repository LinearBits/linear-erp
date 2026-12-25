"""Predictions — browse model outputs stored in ``erp.ml_*`` (business view)."""

from __future__ import annotations

from datetime import date

import pandas as pd
import plotly.express as px
import streamlit as st

from linearml_erp.ui import lib
from linearml_erp.ui.components import tenant_company_inputs


def _numeric_present(df: pd.DataFrame, col: str) -> bool:
    return col in df.columns and bool(pd.to_numeric(df[col], errors="coerce").notna().any())


def _charts(df: pd.DataFrame) -> None:
    # Distributions of value / score.
    left, right = st.columns(2)
    if _numeric_present(df, "value"):
        vals = pd.to_numeric(df["value"], errors="coerce").dropna()
        left.plotly_chart(px.histogram(vals, title="Value distribution"), use_container_width=True)
    if _numeric_present(df, "score"):
        scores = pd.to_numeric(df["score"], errors="coerce").dropna()
        right.plotly_chart(
            px.histogram(scores, title="Score distribution"), use_container_width=True
        )

    # Top-N entities (ranked / recommendation view): prefer score, else value.
    rank_col = (
        "score"
        if _numeric_present(df, "score")
        else ("value" if _numeric_present(df, "value") else None)
    )
    if rank_col:
        top = lib.top_n_frame(df, rank_col, n=15)
        if not top.empty:
            fig = px.bar(top, x="entity_id", y=rank_col, title=f"Top entities by {rank_col}")
            fig.update_layout(xaxis_title="entity")
            st.plotly_chart(fig, use_container_width=True)

    # Forecast horizon: one line per series, exploded from the payload.
    forecast = lib.forecast_frame(df)
    if not forecast.empty:
        fig = px.line(
            forecast,
            x="step",
            y="value",
            color="entity_id",
            markers=True,
            title="Forecast horizon",
        )
        fig.update_layout(xaxis_title="step ahead", yaxis_title="forecast")
        st.plotly_chart(fig, use_container_width=True)


def render() -> None:
    st.title("📈 Predictions")
    st.caption("Model outputs written to ``erp.ml_*`` tables. Filter by task, tenant, and date.")

    tables = lib.list_ml_tables()
    c1, c2, c3 = st.columns([2, 2, 1])
    table = c1.selectbox("Table (erp.ml_*)", tables)
    task = c2.text_input("Task filter", placeholder="e.g. customer.churn").strip() or None
    limit = int(c3.number_input("Max rows", min_value=10, max_value=100_000, value=1000, step=100))

    tenant, company = tenant_company_inputs("preds")
    since: date | None = None
    if st.checkbox("Filter by date"):
        picked = st.date_input("Since")
        if isinstance(picked, date):
            since = picked

    df = lib.load_predictions(
        table, task=task, tenant_id=tenant, company_id=company, since=since, limit=limit
    )
    if df.empty:
        st.info(
            "No predictions found. Train a task, then **Score** it (with writeback) "
            "from Task Detail — or run `linear-ml-erp score <task>` from the CLI."
        )
        return

    st.caption(f"{len(df)} rows from erp.{table}")
    st.dataframe(df, use_container_width=True, hide_index=True)
    _charts(df)
    st.download_button(
        "Download CSV",
        df.to_csv(index=False).encode("utf-8"),
        file_name=f"{table}.csv",
        mime="text/csv",
    )
