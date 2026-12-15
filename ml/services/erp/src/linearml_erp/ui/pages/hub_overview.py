"""Hub Overview — live status + model catalog across ALL hub services.

Every other page in this Streamlit app is ERP-scoped (34 TensorFlow tasks).
This page is the one hub-wide view: it pings the sibling pad (:8092) and
resume (:8091) services over HTTP and renders their reachability, readiness,
and catalog alongside the ERP task count — so operators have one place to see
what's running and trained across the whole hub, not just this service.

Each service keeps its own train/predict contract (see the hub README), so
the catalogs below intentionally look different per service rather than
forcing a single shape.
"""

from __future__ import annotations

import streamlit as st

from linearml_erp.ui import lib


def _status_badge(reachable: bool, detail: dict) -> str:
    if not reachable:
        return "🔴 offline"
    if detail.get("ready") is False:
        return "🟡 reachable, not ready"
    return "🟢 ready"


def _pad_card(pad: dict) -> None:
    st.subheader("pad — linear-pad models")
    st.caption(f"`{pad['base_url']}` · self-owned models for linear-pad (ghostjobs, roles, …)")
    st.markdown(_status_badge(pad["reachable"], pad["detail"]))
    if not pad["reachable"]:
        st.info("pad-api is offline or unreachable — start it with `make pad-serve`.")
        return
    catalog = pad.get("catalog") or []
    if not catalog:
        st.warning("Reachable, but no trained model artifacts yet.")
        return
    st.dataframe(
        [{"module": m["module"], "version": m["version"]} for m in catalog],
        use_container_width=True,
        hide_index=True,
    )


def _erp_card(erp: dict) -> None:
    st.subheader("erp — ERP ML tasks (this service)")
    st.caption(f"`{erp['base_url']}` · 34 TensorFlow tasks over ERP data")
    st.markdown(_status_badge(erp["reachable"], erp["detail"]))
    st.metric("Registered tasks", erp["detail"].get("n_tasks", erp.get("catalog", 0)))


def _resume_card(resume: dict) -> None:
    st.subheader("resume — resume intelligence")
    st.caption(f"`{resume['base_url']}` · spaCy / Spark NLP resume parsing")
    st.markdown(_status_badge(resume["reachable"], resume["detail"]))
    if not resume["reachable"]:
        st.info("resume-api is offline or unreachable — start it with `make resume-serve`.")
        return
    parsers = (resume.get("catalog") or {}).get("parsers")
    formats = (resume.get("catalog") or {}).get("formats")
    n_parsers = len(parsers.get("parsers", [])) if isinstance(parsers, dict) else 0
    n_formats = len(formats.get("formats", [])) if isinstance(formats, dict) else 0
    c1, c2 = st.columns(2)
    c1.metric("Parser engines", n_parsers)
    c2.metric("Supported formats", n_formats)


def render() -> None:
    st.title("🧭 Hub Overview")
    st.caption(
        "Live reachability, readiness, and model/task catalog across all three "
        "hub services. Reload the page to re-probe."
    )

    with st.spinner("Probing pad, erp, and resume…"):
        status = lib.hub_overview()

    cols = st.columns(3)
    with cols[0]:
        _pad_card(status["pad"])
    with cols[1]:
        _erp_card(status["erp"])
    with cols[2]:
        _resume_card(status["resume"])

    st.divider()
    with st.expander("Raw status (debug)"):
        st.json(status)
