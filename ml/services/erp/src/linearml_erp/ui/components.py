"""Shared Streamlit widgets for the hub pages.

Thin rendering helpers only — anything with real logic belongs in
:mod:`linearml_erp.ui.lib` (which is unit-tested). Keeping these here avoids
repeating the page-config, tenant inputs, dashboard links and Evidently embed
across every page.
"""

from __future__ import annotations

from pathlib import Path

import streamlit as st
import streamlit.components.v1 as components

from linearml_erp.ui import lib


def configure_page(title: str, icon: str = "🧠") -> None:
    """Standard wide-layout page config. Must run before other st.* calls."""
    st.set_page_config(page_title=f"linear-ml · {title}", page_icon=icon, layout="wide")


def tenant_company_inputs(key: str) -> tuple[str | None, str | None]:
    """Two side-by-side text inputs; returns (tenant_id, company_id) or Nones."""
    col1, col2 = st.columns(2)
    tenant = col1.text_input("tenant_id", value="", key=f"{key}_tenant", placeholder="all tenants")
    company = col2.text_input(
        "company_id", value="", key=f"{key}_company", placeholder="all companies"
    )
    return (tenant or None), (company or None)


def dashboard_links() -> None:
    """Row of buttons that open the linked open-source dashboards."""
    links = lib.external_links()
    cols = st.columns(len(links))
    for col, (label, url, help_text) in zip(cols, links, strict=False):
        col.link_button(label, url, help=help_text, use_container_width=True)


def render_evidently_html(path: str | None) -> None:
    """Embed an Evidently drift report if the HTML file exists."""
    if not path:
        return
    try:
        html = Path(path).read_text(encoding="utf-8")
    except OSError:
        st.info("No Evidently HTML report on disk for this task yet.")
        return
    components.html(html, height=600, scrolling=True)
