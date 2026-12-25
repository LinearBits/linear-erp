"""Tests for the Streamlit hub.

``ui/lib.py`` is deliberately Streamlit-free (it imports only pandas + core), so
these helper tests run in the base test env with no ``ui`` extra installed. The
optional end-to-end AppTest smoke is skipped unless ``streamlit`` is present.
"""

from __future__ import annotations

import json
from datetime import date
from pathlib import Path

import pandas as pd
import pytest

from linearml_erp.core.config import Settings
from linearml_erp.ui import lib

_EXPECTED_COLUMNS = {
    "domain",
    "task",
    "title",
    "archetype",
    "writes_to",
    "versions",
    "trained",
    "latest_metrics",
}


# --------------------------------------------------------------------------- #
# Catalog
# --------------------------------------------------------------------------- #
def test_task_overview_lists_all_tasks() -> None:
    df = lib.task_overview_df()
    assert len(df) == 34
    assert set(df.columns) >= _EXPECTED_COLUMNS
    assert df["trained"].dtype == bool


def test_domain_counts_sum_matches_catalog() -> None:
    assert int(lib.domain_counts()["tasks"].sum()) == len(lib.task_overview_df())


def test_trained_map_keys_match_catalog() -> None:
    tmap = lib.trained_map()
    assert set(tmap) == set(lib.task_overview_df()["task"])
    assert all(isinstance(v, bool) for v in tmap.values())


# --------------------------------------------------------------------------- #
# predictions_sql — parameterised + identifier-guarded
# --------------------------------------------------------------------------- #
def test_predictions_sql_full_filters() -> None:
    sql, params = lib.predictions_sql(
        "ml_predictions",
        task="customer.churn",
        tenant_id="t1",
        company_id="c1",
        since=date(2026, 1, 1),
        limit=50,
    )
    assert '"erp"."ml_predictions"' in sql
    assert "task = :task" in sql
    assert "tenant_id = :tenant_id" in sql
    assert "company_id = :company_id" in sql
    assert "created_at >= :since" in sql
    assert sql.strip().endswith("LIMIT :limit")
    assert params == {
        "task": "customer.churn",
        "tenant_id": "t1",
        "company_id": "c1",
        "since": "2026-01-01",
        "limit": 50,
    }


def test_predictions_sql_minimal() -> None:
    sql, params = lib.predictions_sql()
    assert "WHERE TRUE" in sql
    assert params == {"limit": 1000}


def test_predictions_sql_limit_is_clamped() -> None:
    _, hi = lib.predictions_sql(limit=10**9)
    assert hi["limit"] == 100_000
    _, lo = lib.predictions_sql(limit=0)
    assert lo["limit"] == 1


@pytest.mark.parametrize("bad", ["preds; DROP TABLE x", "a b", "erp.ml_predictions", "", "1abc"])
def test_predictions_sql_rejects_unsafe_table(bad: str) -> None:
    with pytest.raises(ValueError, match="unsafe table"):
        lib.predictions_sql(bad)


def test_predictions_sql_rejects_unsafe_schema() -> None:
    with pytest.raises(ValueError, match="unsafe schema"):
        lib.predictions_sql("ml_predictions", schema="erp; DROP SCHEMA public")


# --------------------------------------------------------------------------- #
# Chart-data transforms
# --------------------------------------------------------------------------- #
def test_top_n_frame_ranks_desc() -> None:
    df = pd.DataFrame({"entity_id": ["a", "b", "c"], "score": [0.1, 0.9, 0.5]})
    top = lib.top_n_frame(df, "score", n=2)
    assert list(top["entity_id"]) == ["b", "c"]
    assert list(top["score"]) == [0.9, 0.5]


def test_top_n_frame_missing_columns_is_empty() -> None:
    assert lib.top_n_frame(pd.DataFrame({"x": [1]}), "score").empty
    assert lib.top_n_frame(pd.DataFrame({"entity_id": ["a"], "score": ["nan"]}), "score").empty


def test_forecast_frame_explodes_payload() -> None:
    df = pd.DataFrame(
        {
            "entity_id": ["s1", "s2"],
            "payload": [json.dumps({"forecast": [1.0, 2.0, 3.0]}), json.dumps({"other": 1})],
        }
    )
    fc = lib.forecast_frame(df)
    assert list(fc.columns) == ["entity_id", "step", "value"]
    assert len(fc) == 3  # only s1 carries a forecast
    assert list(fc["step"]) == [0, 1, 2]
    assert list(fc["value"]) == [1.0, 2.0, 3.0]
    assert set(fc["entity_id"]) == {"s1"}


def test_forecast_frame_empty_without_payload() -> None:
    assert lib.forecast_frame(pd.DataFrame({"value": [1]})).empty


# --------------------------------------------------------------------------- #
# Links
# --------------------------------------------------------------------------- #
def test_external_links_reflect_settings() -> None:
    s = Settings()
    s.ui.mlflow_url = "http://mlflow.example"
    s.ui.api_url = "http://api.example/"  # trailing slash must collapse
    links = lib.external_links(s)
    assert [label for label, _, _ in links] == [
        "MLflow",
        "Prefect",
        "Label Studio",
        "MinIO",
        "API docs",
    ]
    urls = {label: url for label, url, _ in links}
    assert urls["MLflow"] == "http://mlflow.example"
    assert urls["API docs"] == "http://api.example/docs"


# --------------------------------------------------------------------------- #
# Hub overview — sibling service probes (network calls stubbed)
# --------------------------------------------------------------------------- #
def test_sibling_service_status_unreachable_by_default() -> None:
    # An unused local port: nothing listens there in the test environment.
    status = lib.sibling_service_status("pad", "http://127.0.0.1:1")
    assert status == {
        "service": "pad",
        "base_url": "http://127.0.0.1:1",
        "reachable": False,
        "detail": {},
    }


def test_sibling_service_status_reachable(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(lib, "_fetch_json", lambda url, **_: {"ready": True, "trained": ["a"]})
    status = lib.sibling_service_status("pad", "http://pad-api:8092/")
    assert status["reachable"] is True
    assert status["base_url"] == "http://pad-api:8092"  # trailing slash stripped
    assert status["detail"] == {"ready": True, "trained": ["a"]}


def test_hub_overview_degrades_gracefully_when_siblings_are_down(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    # Force siblings onto a closed port so a developer workstation with pad/resume
    # already running cannot make this test flake green→red.
    from linearml_erp.core.config import get_settings

    monkeypatch.setattr(get_settings().ui, "pad_url", "http://127.0.0.1:1")
    monkeypatch.setattr(get_settings().ui, "resume_url", "http://127.0.0.1:1")
    overview = lib.hub_overview()
    assert set(overview) == {"pad", "erp", "resume"}
    assert overview["pad"]["reachable"] is False
    assert overview["pad"]["catalog"] == []
    assert overview["resume"]["reachable"] is False
    assert overview["resume"]["catalog"] == {"parsers": None, "formats": None}
    assert overview["erp"]["reachable"] is True
    assert overview["erp"]["catalog"] == 34


def test_hub_overview_includes_reachable_siblings(monkeypatch: pytest.MonkeyPatch) -> None:
    def fake_fetch(url: str, **_: object) -> object:
        if url.endswith("/readyz"):
            return {"ready": True}
        if url.endswith("/models"):
            return [{"module": "roles", "version": "v1"}]
        if url.endswith("/api/parsers"):
            return {"parsers": [{"id": "spacy-v1"}]}
        if url.endswith("/api/formats"):
            return {"formats": [{"id": "pdf"}]}
        return None

    monkeypatch.setattr(lib, "_fetch_json", fake_fetch)
    overview = lib.hub_overview()
    assert overview["pad"]["reachable"] is True
    assert overview["pad"]["catalog"] == [{"module": "roles", "version": "v1"}]
    assert overview["resume"]["reachable"] is True
    assert overview["resume"]["catalog"]["parsers"] == {"parsers": [{"id": "spacy-v1"}]}


# --------------------------------------------------------------------------- #
# Optional end-to-end smoke (requires the `ui` extra).
# --------------------------------------------------------------------------- #
def test_home_app_renders_without_exception(monkeypatch: pytest.MonkeyPatch) -> None:
    pytest.importorskip("streamlit")
    from streamlit.testing.v1 import AppTest

    monkeypatch.setenv("LINEAR_ML_USE_SYNTHETIC", "true")
    app_path = Path(__file__).resolve().parents[1] / "src" / "linearml_erp" / "ui" / "app.py"
    at = AppTest.from_file(str(app_path), default_timeout=60).run()
    assert not list(at.exception)
    assert any("linear-ml" in title.value for title in at.title)
