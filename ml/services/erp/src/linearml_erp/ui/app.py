"""linear-ml hub — a single front door over all 34 ML tasks.

Home shows status + links; the operator pages (Tasks, Task Detail, Monitoring)
drive the lifecycle and the business pages (Predictions, Predict) consume
results. Pages are ordered explicitly via ``st.navigation``.

Run it::

    make erp-ui   # or: linear-ml-erp ui / streamlit run src/linearml_erp/ui/app.py
"""

from __future__ import annotations

import plotly.express as px
import streamlit as st

from linearml_erp.core.config import get_settings
from linearml_erp.ui import lib
from linearml_erp.ui.components import configure_page, dashboard_links
from linearml_erp.ui.pages import catalog, detail, hub_overview, monitoring, predict, predictions

configure_page("hub")


def _status_tiles() -> None:
    tasks = lib.task_overview_df()
    trained = int(tasks["trained"].sum()) if not tasks.empty else 0
    n_domains = tasks["domain"].nunique() if not tasks.empty else 0
    s = get_settings()

    c1, c2, c3, c4, c5, c6 = st.columns(6)
    c1.metric("Tasks", len(tasks))
    c2.metric("Trained", trained, help="Tasks with at least one local model version")
    c3.metric("Domains", n_domains)
    c4.metric("Database", "reachable" if lib.db_reachable() else "unreachable")
    c5.metric("Data mode", "synthetic" if s.use_synthetic else "real ERP")
    c6.metric("Writeback", "ERP tables" if s.write_to_erp else "ml schema")


def _domain_chart() -> None:
    counts = lib.domain_counts()
    if counts.empty:
        return
    fig = px.bar(counts, x="domain", y="tasks", text="tasks", title="Tasks by domain")
    fig.update_traces(textposition="outside")
    fig.update_layout(height=340, margin={"l": 10, "r": 10, "t": 40, "b": 10})
    st.plotly_chart(fig, use_container_width=True)


def home() -> None:
    st.title("🧠 linear-ml — ERP ML hub")
    st.caption(
        "TensorFlow models over your ERP data. Operators drive the lifecycle "
        "(Tasks, Task Detail, Monitoring); business users consume results "
        "(Predictions, Predict). Use the sidebar to navigate."
    )
    _status_tiles()
    st.divider()

    left, right = st.columns([2, 1])
    with left:
        _domain_chart()
    with right:
        st.subheader("Open dashboards")
        st.caption("The specialist open-source tools behind the hub:")
        dashboard_links()

    st.divider()
    st.subheader("Quick start")
    st.markdown(
        "- **Hub Overview** — live status + model catalog for pad, erp, and resume.\n"
        "- **Tasks** — browse the full catalog of 34 models and see what's trained.\n"
        "- **Task Detail** — train, score, inspect metrics/versions, and check drift.\n"
        "- **Predictions** — browse results written to the `ml` schema, with charts.\n"
        "- **Predict** — score the latest data (or your own rows) on demand.\n"
        "- **Monitoring** — data-drift across trained tasks (Evidently)."
    )


def main() -> None:
    pages = [
        st.Page(home, title="Home", icon="🏠", url_path="home", default=True),
        st.Page(hub_overview.render, title="Hub Overview", icon="🧭", url_path="hub-overview"),
        st.Page(catalog.render, title="Tasks", icon="📋", url_path="tasks"),
        st.Page(detail.render, title="Task Detail", icon="🔧", url_path="task-detail"),
        st.Page(predictions.render, title="Predictions", icon="📈", url_path="predictions"),
        st.Page(predict.render, title="Predict", icon="⚡", url_path="predict"),
        st.Page(monitoring.render, title="Monitoring", icon="📉", url_path="monitoring"),
    ]
    st.navigation(pages).run()


main()
