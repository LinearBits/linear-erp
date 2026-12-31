"""Focused regression tests for ML backend audit fixes (items 28-51)."""

from __future__ import annotations

import json
from contextlib import contextmanager
from pathlib import Path
from types import SimpleNamespace
from typing import Any

import joblib
import numpy as np
import pandas as pd
import pytest

from linearml_erp.core import db, evaluation, registry, writeback
from linearml_erp.core.archetypes import text as text_archetype
from linearml_erp.core.duckdb_analytics import _strip_sql_comments_and_validate, query_frames_sql
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.promotion import evaluate_promotion
from linearml_erp.core.registry_tasks import get_task
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.serving import Predictor
from linearml_erp.core.task_types import (
    AnomalyTask,
    RetrievalTask,
    TabularSupervisedTask,
    TextClassifierTask,
    VisionClassifierTask,
)
from linearml_erp.core.tenancy import TenantCtx


# --------------------------------------------------------------------------- #
# Items 28-29, 36-46: SQL & task metadata invariants
# --------------------------------------------------------------------------- #
def test_ltv_temporal_split_and_scoring_view() -> None:
    task = get_task("customer.ltv")
    sql = " ".join(task.sql.split())
    assert task.definition_version == 2
    assert task.spec.date_col == "as_of"
    assert "COALESCE(s.sale_date, s.created_at) < b.as_of" in sql
    assert "COALESCE(s.sale_date, s.created_at) >= b.as_of" in sql
    assert "COALESCE(s.sale_date, s.created_at) < b.label_end" in sql
    assert "ltv" not in task.scoring_sql
    assert task.scoring_spec.label is None


def test_next_best_offer_temporal_features_bounded_negatives_and_target() -> None:
    task = get_task("recommendations.next_best_offer")
    sql = " ".join(task.sql.split())
    assert task.output_target == "erp.ml_predictions"
    assert task.definition_version == 2
    assert "spc2.promotion_id <> pairs.promotion_id" in sql
    assert "spc2.created_at < COALESCE(pr.starts_at, pr.created_at)" in sql
    assert "LIMIT 10" in sql
    assert "pr.promotion_type IN ('percentage', 'percentage_off')" in sql
    assert "c.average_order_value" not in sql


def test_ap_anomaly_scopes_baseline_and_excludes_self() -> None:
    task = get_task("anomaly.ap_anomaly")
    sql = " ".join(task.sql.split())
    assert task.definition_version == 2
    assert "GROUP BY e2.tenant_id, e2.company_id, 3" in sql
    assert "v.tenant_id = e.tenant_id" in sql
    assert "v.company_id = e.company_id" in sql
    assert "v.cnt - 1" in sql


def test_attrition_caps_tenure_and_filters_events_at_as_of_or_termination() -> None:
    task = get_task("people.attrition")
    sql = " ".join(task.sql.split())
    assert task.definition_version == 2
    assert "LEAST(b.as_of, COALESCE(e.termination_date, b.as_of))" in sql
    assert "a.work_date <= LEAST(b.as_of, COALESCE(e2.termination_date, b.as_of))" in sql
    assert "<= LEAST(b.as_of, COALESCE(e2.termination_date, b.as_of))" in sql
    assert "a.tenant_id = e.tenant_id" in sql
    assert "pr.tenant_id = e.tenant_id" in sql


def test_predictive_maintenance_caps_age_and_excludes_plain_disposals() -> None:
    task = get_task("ops.predictive_maintenance")
    sql = " ".join(task.sql.split())
    assert task.definition_version == 2
    assert "LEAST(now()::date, COALESCE(a.disposed_at, now())::date)" in sql
    assert "a.status IN ('failed', 'retired', 'disposed')" not in sql
    assert "a.status = 'failed'" in sql


def test_lead_scoring_removes_future_interactions_and_wall_clock_age() -> None:
    task = get_task("customer.lead_scoring")
    sql = " ".join(task.sql.split())
    assert task.definition_version == 3
    assert "ci.created_at <= q.created_at" in sql
    assert "now()" not in sql.lower()
    assert "quote_validity_days" in task.spec.numeric


def test_supplier_leadtime_excludes_self_and_future_receipts() -> None:
    task = get_task("ops.supplier_leadtime")
    sql = " ".join(task.sql.split())
    assert task.definition_version == 2
    assert "po2.id <> po.id" in sql
    assert (
        "COALESCE(gr2.received_at, gr2.receipt_date) < COALESCE(po.issued_at, po.created_at)" in sql
    )
    assert "pl.tenant_id = po.tenant_id" in sql


def test_nlp_tasks_remove_priority_fallback_and_dense_rank() -> None:
    triage = get_task("nlp.ticket_triage")
    auto_cat = get_task("nlp.auto_categorization")
    assert "t.priority" not in triage.sql
    assert "dense_rank" not in triage.sql.lower()
    assert "dense_rank" not in auto_cat.sql.lower()
    assert triage.definition_version == 2
    assert auto_cat.definition_version == 2


def test_pricing_and_yield_sql_fixes() -> None:
    elasticity = get_task("pricing.price_elasticity")
    e_sql = " ".join(elasticity.sql.split())
    assert "date_trunc('day', si.created_at)::date" in e_sql
    assert "LEFT JOIN LATERAL" in e_sql and "LIMIT 1" in e_sql
    assert "competitor_price" not in e_sql
    assert "previous_price" in elasticity.spec.numeric

    uplift = get_task("pricing.promo_uplift")
    u_sql = " ".join(uplift.sql.split())
    assert "DISTINCT ON (spc.tenant_id, spc.company_id, spc.sale_id)" in u_sql
    assert "avg(daily_units) AS base_units" in u_sql
    assert "pr.promotion_type IN ('percentage', 'percentage_off')" in u_sql

    markdown = get_task("pricing.markdown_optimization")
    m_sql = " ".join(markdown.sql.split())
    assert "avg(daily_qty) AS avg_daily_sales" in m_sql
    assert "NULLIF(b.raw_payload->>'initial_quantity', '')::double precision > 0" in m_sql
    assert (
        "NULLIF(b.raw_payload->>'initial_quantity', '')::double precision, b.quantity"
        not in m_sql
    )

    yld = get_task("ops.yield_prediction")
    y_sql = " ".join(yld.sql.split())
    assert "abs(sm.quantity)" not in y_sql
    assert "NULLIF(sm.raw_payload->>'output_quantity', '')::double precision >= 0" in y_sql
    assert "NULLIF(sm.raw_payload->>'input_quantity', '')::double precision > 0" in y_sql


# --------------------------------------------------------------------------- #
# Item 30: db.executemany tenant isolation & grouping
# --------------------------------------------------------------------------- #
def test_executemany_rejects_mixed_tenant_when_explicit(monkeypatch: pytest.MonkeyPatch) -> None:
    rows = [{"id": "1", "tenant_id": "t-a"}, {"id": "2", "tenant_id": "t-b"}]
    with pytest.raises(ValueError, match="mixes tenant_id"):
        db.executemany("UPDATE t SET x = 1 WHERE id = :id", rows, tenant_id="t-a")


def test_executemany_groups_rows_by_tenant_when_omitted(monkeypatch: pytest.MonkeyPatch) -> None:
    calls: list[tuple[str, Any]] = []

    class _FakeConn:
        def execute(self, stmt: Any, params: Any = None) -> Any:
            calls.append((str(stmt), params))
            return SimpleNamespace(rowcount=len(params) if isinstance(params, list) else 1)

    class _FakeEngine:
        @contextmanager
        def begin(self):
            yield _FakeConn()

    monkeypatch.setattr(db, "get_engine", lambda: _FakeEngine())
    monkeypatch.setattr(db.get_settings().db, "url", "postgresql+psycopg://localhost/db")

    rows = [
        {"id": "1", "tenant_id": "t-a"},
        {"id": "2", "tenant_id": "t-b"},
        {"id": "3", "tenant_id": "t-a"},
    ]
    changed = db.executemany("UPDATE t SET x = 1 WHERE id = :id", rows)
    assert changed == 3
    assert len(calls) == 4
    assert calls[0][1] == {"tid": "t-a"}
    assert [r["id"] for r in calls[1][1]] == ["1", "3"]
    assert calls[2][1] == {"tid": "t-b"}
    assert [r["id"] for r in calls[3][1]] == ["2"]


# --------------------------------------------------------------------------- #
# Item 31: duckdb read-only comment stripping & multi-statement guard
# --------------------------------------------------------------------------- #
def test_duckdb_guard_strips_comments_and_blocks_multi_statements() -> None:
    assert _strip_sql_comments_and_validate("/* hi */ SELECT ';' AS semi -- trailing") == (
        "SELECT ';' AS semi"
    )
    assert _strip_sql_comments_and_validate("SELECT /* outer /* inner */ */ 1") == "SELECT   1"
    with pytest.raises(ValueError, match="read-only"):
        query_frames_sql("/* sneaky */ DELETE FROM t", {})
    with pytest.raises(ValueError, match="Multi-statement"):
        query_frames_sql("SELECT 1; DROP TABLE t", {})
    with pytest.raises(ValueError, match="Unterminated"):
        query_frames_sql("SELECT /* unclosed", {})


# --------------------------------------------------------------------------- #
# Item 32: promotion rejects bool metrics
# --------------------------------------------------------------------------- #
def test_promotion_rejects_boolean_metrics() -> None:
    cfg = TaskConfig(
        acceptance_min_metrics={"auc": 0.6},
        promotion_metric="auc",
        promotion_require_acceptance=True,
        promotion_require_test=True,
    )
    decision = evaluate_promotion({"auc": True, "evaluation_test_rows": True}, cfg)
    assert decision.eligible is False
    assert decision.candidate_metric is None
    assert any("test evaluation" in r for r in decision.reasons)
    assert any("missing or non-finite" in r for r in decision.reasons)


# --------------------------------------------------------------------------- #
# Item 33: serving.predict_records validation -> 422
# --------------------------------------------------------------------------- #
def test_predict_records_validates_columns_and_numeric_values(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    predictor = Predictor()
    spec = FeatureSpec(id_cols=["customer_id"], numeric=["balance"], categorical=["tier"])
    fake_task = SimpleNamespace(
        spec=spec,
        predict=lambda _m, ds: Predictions(
            ds.frame[["customer_id"]].assign(prediction=1),
            "customer.churn",
            value_col="prediction",
        ),
    )
    monkeypatch.setattr(
        predictor,
        "_load",
        lambda _n, _c=None: SimpleNamespace(version="v1", model=None, task=fake_task),
    )
    with pytest.raises(ValueError, match="Missing required columns"):
        predictor.predict_records("customer.churn", [{"customer_id": "c1", "tier": "gold"}])
    with pytest.raises(ValueError, match="Invalid"):
        predictor.predict_records(
            "customer.churn", [{"customer_id": "c1", "balance": "not-a-num", "tier": "gold"}]
        )
    with pytest.raises(ValueError, match="Invalid"):
        predictor.predict_records(
            "customer.churn", [{"customer_id": "c1", "balance": True, "tier": "gold"}]
        )
    ok = predictor.predict_records(
        "customer.churn", [{"customer_id": "c1", "balance": 12.5, "tier": "gold"}]
    )
    assert ok == [{"customer_id": "c1", "prediction": 1}]

    pytest.importorskip("fastapi")
    from fastapi.testclient import TestClient

    from linearml_erp.api import create_app

    monkeypatch.setattr("linearml_erp.core.serving.get_predictor", lambda: predictor)
    with TestClient(create_app()) as client:
        resp = client.post(
            "/predict/customer.churn",
            json={"records": [{"customer_id": "c1", "balance": "bad", "tier": "gold"}]},
        )
    assert resp.status_code == 422
    assert resp.json()["detail"]["code"] == "invalid_payload"


# --------------------------------------------------------------------------- #
# Item 34: api promote_scaffold guard
# --------------------------------------------------------------------------- #
def test_api_blocks_promote_scaffold_in_prod_and_unauthenticated(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    pytest.importorskip("fastapi")
    from fastapi.testclient import TestClient

    from linearml_erp.api import create_app
    from linearml_erp.core.config import get_settings

    settings = get_settings()
    monkeypatch.setattr(settings.api, "api_key", None)
    with TestClient(create_app()) as client:
        res = client.post("/train/vision.image_tagging", json={"promote_scaffold": True})
        assert res.status_code == 403
        assert res.json()["detail"]["code"] == "scaffold_promotion_forbidden"

    monkeypatch.setattr(settings, "environment", "production")
    monkeypatch.setattr(settings.api, "api_key", "secret")
    with TestClient(create_app()) as client:
        res = client.post(
            "/train/vision.image_tagging",
            json={"promote_scaffold": True},
            headers={"Authorization": "Bearer secret", "X-Tenant-Id": "t1"},
        )
        assert res.status_code == 403
        assert res.json()["detail"]["code"] == "scaffold_promotion_forbidden"


def test_api_limits_concurrent_training_per_tenant(monkeypatch: pytest.MonkeyPatch) -> None:
    pytest.importorskip("fastapi")
    from concurrent.futures import ThreadPoolExecutor
    from threading import Event

    from fastapi.testclient import TestClient
    from linearml_core.predict_workers import PredictWorkers

    from linearml_erp.api import create_app
    from linearml_erp.core.config import get_settings

    settings = get_settings()
    monkeypatch.setattr(settings, "environment", "development")
    monkeypatch.setattr(settings.api, "api_key", None)

    orig_init = PredictWorkers.__init__

    def two_worker_train(self: Any, max_workers: int, *args: Any, **kwargs: Any) -> None:
        orig_init(self, 2 if max_workers == 1 else max_workers, *args, **kwargs)

    monkeypatch.setattr(PredictWorkers, "__init__", two_worker_train)

    started = Event()
    release = Event()

    def slow_train(*_a: Any, **_k: Any) -> Any:
        started.set()
        assert release.wait(5)
        return SimpleNamespace(promoted=False, metrics={}, run_id="r1", promotion={})

    monkeypatch.setattr(
        "linearml_erp.core.registry_tasks.get_task",
        lambda _name: SimpleNamespace(run_training=slow_train),
    )

    with TestClient(create_app()) as client, ThreadPoolExecutor(2) as pool:
        first = pool.submit(
            lambda: client.post("/train/customer.churn", json={}, headers={"X-Tenant-Id": "t-same"})
        )
        try:
            assert started.wait(5)
            second = client.post(
                "/train/customer.churn", json={}, headers={"X-Tenant-Id": "t-same"}
            )
            assert second.status_code == 429
            assert second.json()["detail"]["code"] == "tenant_train_busy"
            assert second.headers.get("Retry-After") == "5"
        finally:
            release.set()
        assert first.result(timeout=5).status_code == 200


# --------------------------------------------------------------------------- #
# Item 35: writeback entity priority & distance validation
# --------------------------------------------------------------------------- #
def test_writeback_entity_priority_and_invalid_distances(monkeypatch: pytest.MonkeyPatch) -> None:
    df = pd.DataFrame({"order_id": ["o1"], "customer_id": ["c1"], "id": ["i1"]})
    assert writeback._guess_entity_col(df) == "customer_id"
    assert writeback._guess_entity_col(df[["order_id", "id"]]) == "id"
    assert writeback._guess_entity_col(df, preferred=("order_id",)) == "order_id"

    captured: list[dict[str, Any]] = []
    monkeypatch.setattr(
        writeback.db,
        "executemany",
        lambda _sql, rows, *, tenant_id=None: captured.extend(rows) or len(rows),
    )
    seg_df = pd.DataFrame(
        {
            "order_id": ["o1", "o2", "o3", "o4"],
            "customer_id": ["c1", "c2", "c3", "c4"],
            "prediction": [0, 1, 2, 3],
            "distance": [-1.0, -0.5, float("nan"), 1.0],
        }
    )
    preds = Predictions(
        seg_df, "customer.segmentation", value_col="prediction", score_col="distance"
    )
    writeback.to_customer_segments("customer.segmentation", preds, TenantCtx(tenant_id="t1"))
    assert [r["customer_id"] for r in captured] == ["c1", "c2", "c3", "c4"]
    assert captured[0]["confidence"] is None
    assert captured[1]["confidence"] is None
    assert captured[2]["confidence"] is None
    assert captured[3]["confidence"] == 0.5


# --------------------------------------------------------------------------- #
# Items 41-42: TextClassifierTask persists stable label_to_id across retrains
# --------------------------------------------------------------------------- #
class _StringLabelTextTask(TextClassifierTask):
    name = "tests.string_label_text"
    objective = "multiclass"
    num_classes = 4
    spec = FeatureSpec(id_cols=["id"], text=["body"], label="category")


class _ConstantMulticlassModel:
    def __init__(self, n_classes: int) -> None:
        self.n_classes = n_classes

    def fit(self, x, y, validation_data=None, epochs=1, batch_size=32, verbose=0):
        del x, y, validation_data, epochs, batch_size, verbose
        return self

    def predict(self, texts, verbose=0):
        del verbose
        out = np.zeros((len(texts), self.n_classes), dtype="float32")
        out[:, 0] = 1.0
        return out


def test_text_classifier_persists_and_preserves_label_map(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(registry, "get_settings", lambda: SimpleNamespace(data_dir=tmp_path))
    monkeypatch.setattr(
        text_archetype, "_save_keras", lambda m, p: joblib.dump(m, p / "stub.joblib")
    )
    monkeypatch.setattr(text_archetype, "_load_keras", lambda p: joblib.load(p / "stub.joblib"))

    ds1 = Dataset(
        pd.DataFrame(
            {
                "id": ["1", "2", "3", "4", "5", "6"],
                "body": ["a", "b", "c", "a", "b", "c"],
                "category": ["travel", "meals", "office", "travel", "meals", "office"],
            }
        ),
        _StringLabelTextTask.spec,
        kind="text",
    )
    task = _StringLabelTextTask()
    cfg = TaskConfig(epochs=1, batch_size=4, val_split=0.2, test_split=0.2)
    n1 = task._resolve_num_classes(ds1)
    assert n1 == 3
    m1, _ = task.fit(_ConstantMulticlassModel(n1), ds1, cfg)
    vdir = registry.new_version_dir(task.name, scope=None)
    task.save_model(m1, vdir)
    registry.write_metadata(vdir, {"definition_version": 1, "production_eligible": True})
    vdir = registry.publish_version(task.name, vdir, scope=None)
    registry.set_latest(task.name, vdir, scope=None)

    meta = json.loads((vdir / "text-meta.json").read_text(encoding="utf-8"))
    assert meta["label_to_id"] == {"meals": 0, "office": 1, "travel": 2}
    assert meta["id_to_label"] == {"0": "meals", "1": "office", "2": "travel"}

    preds = task.predict(m1, ds1)
    assert "label" in preds.frame.columns
    assert set(preds.frame["label"]) == {"meals"}

    # Retrain with a brand new label that sorts first ("auto"): existing IDs must NOT shift!
    retrainer = _StringLabelTextTask()
    retrainer._label_to_id = retrainer._load_incumbent_label_map(None)
    ds2 = Dataset(
        pd.DataFrame(
            {
                "id": ["1", "2", "3", "4"],
                "body": ["a", "b", "c", "d"],
                "category": ["auto", "meals", "office", "travel"],
            }
        ),
        _StringLabelTextTask.spec,
        kind="text",
    )
    assert retrainer._resolve_num_classes(ds2) == 4
    assert retrainer._label_to_id == {"meals": 0, "office": 1, "travel": 2, "auto": 3}


# --------------------------------------------------------------------------- #
# Item 47: tabular binary never falls back to index -1
# --------------------------------------------------------------------------- #
class _SingleClassTabularTask(TabularSupervisedTask):
    name = "tests.single_class_binary"
    objective = "binary"
    spec = FeatureSpec(id_cols=["id"], numeric=["x"], label="y")


def test_tabular_binary_rejects_single_class_and_avoids_negative_index() -> None:
    task = _SingleClassTabularTask()
    single_model = SimpleNamespace(
        classes_=np.array([0]),
        predict_proba=lambda x: np.ones((len(x), 1), dtype=float),
    )
    probs = task._binary_positive_proba(single_model, pd.DataFrame({"x": [1.0, 2.0]}))
    np.testing.assert_array_equal(probs, np.array([0.0, 0.0]))

    ds = Dataset(
        pd.DataFrame({"id": [str(i) for i in range(10)], "x": range(10), "y": [0] * 10}),
        _SingleClassTabularTask.spec,
    )
    sk_model = task.build_model(ds, TaskConfig(estimator="classification.logistic_regression"))
    with pytest.raises(ValueError, match="both classes"):
        task.fit(sk_model, ds, TaskConfig(estimator="classification.logistic_regression"))


# --------------------------------------------------------------------------- #
# Item 48: vision _latest_model respects _artifact_scope
# --------------------------------------------------------------------------- #
class _ScopedVisionTask(VisionClassifierTask):
    name = "tests.scoped_vision"


def test_vision_latest_model_passes_artifact_scope(monkeypatch: pytest.MonkeyPatch) -> None:
    seen_scopes: list[str | None] = []

    def fake_latest_dir(_name: str, *, scope: str | None = None) -> Path:
        seen_scopes.append(scope)
        return Path("/tmp/model-v1")

    monkeypatch.setattr(registry, "latest_dir", fake_latest_dir)
    task = _ScopedVisionTask()
    task._artifact_scope = "tenant-a__company-1"
    monkeypatch.setattr(task, "load_model", lambda _p: "loaded")
    assert task._latest_model() == ("loaded", Path("/tmp/model-v1"))
    assert task._latest_model(scope="tenant-b__company-2") == ("loaded", Path("/tmp/model-v1"))
    assert seen_scopes == ["tenant-a__company-1", "tenant-b__company-2"]


# --------------------------------------------------------------------------- #
# Item 49: anomaly autoencoder threshold unset error & validation split
# --------------------------------------------------------------------------- #
class _SimpleAnomalyTask(AnomalyTask):
    name = "tests.anomaly_threshold_guard"
    spec = FeatureSpec(id_cols=["id"], numeric=["x"])


def test_anomaly_predict_requires_fitted_threshold() -> None:
    task = _SimpleAnomalyTask()
    ds = Dataset(pd.DataFrame({"id": ["1", "2"], "x": [0.0, 1.0]}), _SimpleAnomalyTask.spec)
    fake_model = SimpleNamespace(predict=lambda x, verbose=0: np.zeros_like(x))
    with pytest.raises(RuntimeError, match="threshold is unset"):
        task.predict(fake_model, ds)


def test_anomaly_autoencoder_fits_threshold_on_validation_split() -> None:
    class _FakeNorm:
        def adapt(self, _x):
            return None

    class _FakeAE:
        def get_layer(self, _name):
            return _FakeNorm()

        def fit(self, *_a, **_k):
            return None

        def predict(self, x, verbose=0):
            del verbose
            return np.zeros_like(x)

    task = _SimpleAnomalyTask()
    # Early rows (train) are 0.0; later rows (validation/test) are 10.0 so mse=100.0
    frame = pd.DataFrame(
        {"id": [str(i) for i in range(100)], "x": [0.0] * 70 + [10.0] * 30}
    )
    ds = Dataset(frame, _SimpleAnomalyTask.spec)
    cfg = TaskConfig(epochs=1, val_split=0.2, test_split=0.1, seed=42)
    _, _, _ = ds.split(cfg.val_split, cfg.test_split, cfg.seed)
    _, val, _ = ds.split(cfg.val_split, cfg.test_split, cfg.seed)
    expected = float(np.quantile(val["x"].to_numpy(dtype=float) ** 2, task.quantile))
    _, metrics = task.fit(_FakeAE(), ds, cfg)
    assert metrics["threshold"] == pytest.approx(expected)


# --------------------------------------------------------------------------- #
# Item 50: retrieval empty batch preserves output columns
# --------------------------------------------------------------------------- #
class _DummyRetrievalTask(RetrievalTask):
    name = "tests.empty_retrieval"
    user_col = "customer_id"


def test_retrieval_empty_predict_preserves_columns() -> None:
    task = _DummyRetrievalTask()
    empty_ds = Dataset(
        pd.DataFrame({"customer_id": pd.Series(dtype=str)}),
        FeatureSpec(id_cols=["customer_id"]),
    )
    preds = task.predict({"top": ["p1"]}, empty_ds)
    assert preds.frame.empty
    assert list(preds.frame.columns) == ["customer_id", "recommendations"]


# --------------------------------------------------------------------------- #
# Item 51: evaluation.regression_metrics excludes zero targets from MAPE
# --------------------------------------------------------------------------- #
def test_regression_metrics_mape_excludes_zero_targets() -> None:
    m = evaluation.regression_metrics(np.array([0.0, 10.0, 20.0]), np.array([5.0, 12.0, 18.0]))
    # Non-zero targets: |12-10|/10 = 0.2, |18-20|/20 = 0.1 -> mean = 15%
    assert m["mape"] == pytest.approx(15.0)

    all_zero = evaluation.regression_metrics(np.array([0.0, 0.0]), np.array([1.0, 2.0]))
    assert np.isnan(all_zero["mape"])
