"""Tasks — the full catalog of registered models (operator view)."""

from __future__ import annotations

import streamlit as st

from linearml_erp.ui import lib


def render() -> None:
    st.title("📋 Task catalog")
    st.caption("Every registered ML task, its archetype, and whether it's trained.")

    df = lib.task_overview_df()
    domains = ["(all)", *sorted(df["domain"].unique())] if not df.empty else ["(all)"]

    c1, c2, c3 = st.columns([1, 1, 2])
    domain = c1.selectbox("Domain", domains)
    trained_only = c2.checkbox("Trained only")
    query = c3.text_input("Search", placeholder="task or title contains…").strip().lower()

    view = df
    if domain != "(all)":
        view = view[view["domain"] == domain]
    if trained_only:
        view = view[view["trained"]]
    if query:
        mask = view["task"].str.lower().str.contains(query) | view[
            "title"
        ].str.lower().str.contains(query)
        view = view[mask]

    st.dataframe(view, use_container_width=True, hide_index=True)
    st.caption(
        f"{len(view)} of {len(df)} tasks. Open **Task Detail** to train, score, or check drift."
    )
