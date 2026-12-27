"""Writeback: safe ml-schema fallback + opt-in ERP adapter dispatch.

ERP-adapter tests capture the DB calls instead of executing them, so the suite
never writes to a real database (and never needs one).
"""

from __future__ import annotations

import json
from types import SimpleNamespace
from typing import Any

import pandas as pd

from linearml_erp.core import config, writeback
from linearml_erp.core.schemas import Predictions
from linearml_erp.core.tenancy import TenantCtx


def _ctx() -> TenantCtx:
    return TenantCtx(tenant_id=None, company_id=None)


# --------------------------------------------------------------------------- #
# Safe default path (no ERP writes).
# --------------------------------------------------------------------------- #
def test_write_parquet_fallback() -> None:
    df = pd.DataFrame(
        {"customer_id": ["c1", "c2", "c3"], "prediction": [1, 0, 1], "score": [0.9, 0.2, 0.7]}
    )
    preds = Predictions(df, "customer.churn", value_col="prediction", score_col="score")
    dest = writeback.write("customer.churn", preds, TenantCtx.resolve())
    assert dest["rows"] == 3
    assert dest["destination"].endswith(".parquet")


def test_normalize_picks_entity_column() -> None:
    df = pd.DataFrame({"product_id": ["p1"], "prediction": [3.0]})
    preds = Predictions(df, "forecasting.demand_forecast", value_col="prediction")
    norm = writeback._normalize("forecasting.demand_forecast", preds, TenantCtx.resolve())
    assert norm["entity_type"].iloc[0] == "product_id"
    assert norm["entity_id"].iloc[0] == "p1"
    assert float(norm["value"].iloc[0]) == 3.0


def test_ml_table_routing() -> None:
    assert writeback._ml_table("erp.ml_recommendations") == "ml_recommendations"
    assert writeback._ml_table("erp.ml_predictions") == "ml_predictions"
    assert writeback._ml_table("ml.recommendations") == "ml_recommendations"
    assert writeback._ml_table("ml.predictions") == "ml_predictions"
    assert writeback._ml_table("ai_predictions") == "ml_predictions"
    assert writeback._ml_table(None) == "ml_predictions"


# --------------------------------------------------------------------------- #
# Opt-in ERP dispatch — DB calls are recorded, never executed.
# --------------------------------------------------------------------------- #
class _Recorder:
    def __init__(self) -> None:
        self.many: list[tuple[str, list[dict[str, Any]]]] = []
        self.many_tenants: list[str | None] = []
        self.one: list[tuple[str, Any]] = []
        self.one_tenants: list[str | None] = []

    def executemany(
        self, sql: str, rows: list[dict[str, Any]], *, tenant_id: str | None = None
    ) -> int:
        self.many.append((sql, rows))
        self.many_tenants.append(tenant_id)
        return len(rows)

    def execute(self, sql: str, params: Any = None, *, tenant_id: str | None = None) -> None:
        self.one.append((sql, params))
        self.one_tenants.append(tenant_id)


def _enable_erp(monkeypatch: Any, rec: _Recorder, *, write_to_erp: bool = True) -> None:
    real = config.get_settings()
    stub = SimpleNamespace(write_to_erp=write_to_erp, db=real.db, data_path=real.data_path)
    monkeypatch.setattr(writeback, "get_settings", lambda: stub)
    monkeypatch.setattr(writeback.db, "executemany", rec.executemany)
    monkeypatch.setattr(writeback.db, "execute", rec.execute)


def test_ai_predictions_dispatch(monkeypatch: Any) -> None:
    rec = _Recorder()
    _enable_erp(monkeypatch, rec)
    df = pd.DataFrame({"customer_id": ["c1", "c2"], "prediction": [1, 0], "score": [0.8, 0.3]})
    preds = Predictions(df, "customer.churn", value_col="prediction", score_col="score")
    out = writeback.write("customer.churn", preds, _ctx(), "ai_predictions")
    assert out == {"destination": "ai_predictions", "rows": 2}
    sql, rows = rec.many[0]
    assert "INSERT INTO ai_predictions" in sql
    assert rows[0]["target_entity_id"] == "c1"
    assert rows[0]["predicted_value"] == 1.0
    assert rows[0]["confidence"] == 0.8
    assert rows[0]["id"].startswith("mlp_")
    assert json.loads(rows[0]["raw_payload"])["customer_id"] == "c1"


def test_forecasts_stay_in_the_ml_schema_with_erp_writes_on(monkeypatch: Any) -> None:
    rec = _Recorder()
    _enable_erp(monkeypatch, rec)
    written: list[str] = []
    monkeypatch.setattr(
        writeback.db, "write_df", lambda df, table, **_k: written.append(table) or len(df)
    )
    df = pd.DataFrame(
        {"series_id": ["s1"], "prediction": [10.0], "forecast": [json.dumps([1.0, 2.0, 3.0])]}
    )
    preds = Predictions(df, "forecasting.demand_forecast", value_col="prediction")
    out = writeback.write("forecasting.demand_forecast", preds, _ctx(), "forecast_predictions")
    assert out["rows"] == 1
    assert written == ["ml_predictions"]
    assert not rec.many and not rec.one


def test_parquet_fallback_keeps_each_scope_and_run(monkeypatch: Any) -> None:
    monkeypatch.setattr(writeback.db, "write_df", lambda *_a, **_k: 1 / 0)
    df = pd.DataFrame({"customer_id": ["c1"], "prediction": [1], "score": [0.9]})
    preds = Predictions(df, "customer.churn", value_col="prediction", score_col="score")
    a = TenantCtx(tenant_id="00000000-0000-0000-0000-00000000000a", company_id="ca")
    b = TenantCtx(tenant_id="00000000-0000-0000-0000-00000000000b", company_id="cb")
    paths = [
        writeback.write("customer.churn", preds, a)["destination"],
        writeback.write("customer.churn", preds, b)["destination"],
        writeback.write("customer.churn", preds, a)["destination"],
    ]
    assert len(set(paths)) == 3
    assert a.artifact_scope in paths[0] and b.artifact_scope in paths[1]


def test_customer_segments_dispatch(monkeypatch: Any) -> None:
    rec = _Recorder()
    _enable_erp(monkeypatch, rec)
    ctx = TenantCtx(tenant_id="00000000-0000-0000-0000-00000000000a", company_id="comp-1")
    df = pd.DataFrame({"customer_id": ["c1"], "prediction": [2], "distance": [1.0]})
    preds = Predictions(df, "customer.segmentation", value_col="prediction", score_col="distance")
    writeback.write("customer.segmentation", preds, ctx, "customers.ai_segment*")
    sql, rows = rec.many[0]
    assert "UPDATE customers" in sql
    assert "CAST(:company_id AS text)" in sql
    assert "c.company_id = CAST(:company_id AS text)" in sql
    assert rows[0]["company_id"] == "comp-1"
    assert rows[0]["segment_name"] == "Segment 2"
    assert rows[0]["confidence"] == 0.5  # 1 / (1 + distance)
    assert json.loads(rows[0]["segment_json"])["cluster"] == 2
    assert rec.many_tenants == [ctx.tenant_id]


def test_pgvector_dispatch(monkeypatch: Any) -> None:
    rec = _Recorder()
    _enable_erp(monkeypatch, rec)
    ctx = TenantCtx(tenant_id="00000000-0000-0000-0000-00000000000b", company_id="comp-2")
    df = pd.DataFrame({"product_id": ["p1"], "embedding": [json.dumps([0.1, 0.2])]})
    preds = Predictions(df, "nlp.semantic_search", value_col="embedding")
    writeback.write("nlp.semantic_search", preds, ctx, "pgvector")
    sql, rows = rec.many[0]
    assert "CAST(:embedding AS vector)" in sql
    assert rows[0]["embedding"] == "[0.1, 0.2]"
    assert rows[0]["entity_id"] == "p1"
    assert rows[0]["company_id"] == "comp-2"
    assert "t.company_id = CAST(:company_id AS text)" in sql
    assert "CAST(:company_id AS uuid)" not in sql
    assert rec.many_tenants == [ctx.tenant_id]


def test_erp_disabled_falls_back_to_ml(monkeypatch: Any) -> None:
    rec = _Recorder()
    _enable_erp(monkeypatch, rec, write_to_erp=False)
    df = pd.DataFrame({"customer_id": ["c1"], "prediction": [1], "score": [0.9]})
    preds = Predictions(df, "customer.churn", value_col="prediction", score_col="score")
    out = writeback.write("customer.churn", preds, _ctx(), "ai_predictions")
    assert not rec.many  # no ERP write attempted
    assert out["destination"].endswith(".parquet")


def test_erp_error_falls_back_to_ml(monkeypatch: Any) -> None:
    rec = _Recorder()
    _enable_erp(monkeypatch, rec)

    def boom(sql: str, rows: list[dict[str, Any]], *, tenant_id: str | None = None) -> int:
        raise RuntimeError("read-only role: permission denied")

    monkeypatch.setattr(writeback.db, "executemany", boom)
    df = pd.DataFrame({"customer_id": ["c1"], "prediction": [1], "score": [0.9]})
    preds = Predictions(df, "customer.churn", value_col="prediction", score_col="score")
    out = writeback.write("customer.churn", preds, _ctx(), "ai_predictions")
    assert out["destination"].endswith(".parquet")  # ERP failure -> safe fallback


def test_db_execute_and_executemany_apply_rls(monkeypatch: Any) -> None:
    from contextlib import contextmanager

    from linearml_erp.core import db

    executed: list[tuple[str, Any]] = []

    class _FakeConn:
        def execute(self, stmt: Any, params: Any = None) -> Any:
            executed.append((str(stmt), params))
            return SimpleNamespace(rowcount=changed)

    class _FakeEngine:
        @contextmanager
        def begin(self):
            yield _FakeConn()

    changed = 1
    monkeypatch.setattr(db, "get_engine", lambda: _FakeEngine())

    tid = "00000000-0000-0000-0000-000000000010"
    db.execute("UPDATE customers SET updated_at = now()", {"id": "c1"}, tenant_id=tid)
    assert "set_config('app.tenant_id'" in executed[0][0]
    assert executed[0][1] == {"tid": tid}
    assert "UPDATE customers" in executed[1][0]

    executed.clear()
    rows = [{"id": "c1", "tenant_id": tid}]
    count = db.executemany(
        "UPDATE customers SET updated_at = now() WHERE id = :id", rows, tenant_id=tid
    )
    assert count == 1
    assert "set_config('app.tenant_id'" in executed[0][0]
    assert executed[0][1] == {"tid": tid}
    assert executed[1][1] == rows

    # A record that is gone changes no row, and is not reported as written.
    changed = 0
    assert db.executemany("UPDATE customers SET updated_at = now()", rows, tenant_id=tid) == 0


def test_write_df_inserts_in_the_tenants_scope_without_creating_the_schema(
    monkeypatch: Any,
) -> None:
    from contextlib import contextmanager

    from linearml_erp.core import db

    executed: list[tuple[str, Any]] = []

    class _FakeConn:
        def execute(self, stmt: Any, params: Any = None) -> Any:
            executed.append((str(stmt), params))
            return SimpleNamespace(rowcount=2, scalar=lambda: 1)

    class _FakeEngine:
        @contextmanager
        def begin(self):
            yield _FakeConn()

    monkeypatch.setattr(db, "get_engine", lambda: _FakeEngine())
    ctx = TenantCtx(tenant_id="00000000-0000-0000-0000-00000000000a", company_id="c1")
    df = pd.DataFrame({"product_id": ["p1", None], "prediction": [3.0, float("nan")]})
    preds = Predictions(df, "forecasting.demand_forecast", value_col="prediction")
    out = writeback.write("forecasting.demand_forecast", preds, ctx)
    assert out == {"destination": "erp.ml_predictions", "rows": 2}
    assert not any("CREATE SCHEMA" in sql for sql, _ in executed)
    sql, rows = executed[-1]
    assert "CAST(:tenant_id AS uuid)" in sql and "CAST(:payload AS jsonb)" in sql
    assert executed[-2][1] == {"tid": ctx.tenant_id}
    # A missing number is null: jsonb refuses NaN, and "nan" is no record id.
    assert json.loads(rows[1]["payload"]) == {"product_id": None, "prediction": None}
    assert rows[1]["value"] is None and rows[1]["entity_id"] is None


def test_customer_without_a_cluster_is_not_put_in_the_first_one(monkeypatch: Any) -> None:
    rec = _Recorder()
    _enable_erp(monkeypatch, rec)
    df = pd.DataFrame(
        {
            "customer_id": ["c1", "c2", None],
            "prediction": [0, float("nan"), 1],
            "distance": [1.0] * 3,
        }
    )
    preds = Predictions(df, "customer.segmentation", value_col="prediction", score_col="distance")
    writeback.write("customer.segmentation", preds, _ctx(), "customers.ai_segment*")
    assert [r["customer_id"] for r in rec.many[0][1]] == ["c1"]


def test_db_pooled_reads_never_set_a_bypass_setting(monkeypatch: Any) -> None:
    from contextlib import contextmanager

    import pytest

    from linearml_erp.core import db
    from linearml_erp.core.config import DBSettings

    assert DBSettings().pooled_bypass_rls is False

    executed: list[str] = []

    class _Result:
        def __init__(self, value: Any) -> None:
            self._value = value

        def scalar(self) -> Any:
            return self._value

    class _FakeConn:
        def __init__(self, bypasses: bool) -> None:
            self.bypasses = bypasses

        def execute(self, stmt: Any, params: Any = None) -> _Result:
            executed.append(str(stmt))
            return _Result(self.bypasses)

    def _engine(conn: _FakeConn) -> Any:
        class _FakeEngine:
            @contextmanager
            def begin(self):
                yield conn

        return _FakeEngine()

    monkeypatch.setattr(db, "get_engine", lambda: _engine(_FakeConn(bypasses=False)))
    db.execute("UPDATE erp.ml_runs SET updated_at = now()")
    assert "set_config('app.tenant_id', ''" in executed[0]
    assert not any("bypass_rls" in stmt for stmt in executed)

    settings = db.get_settings()
    monkeypatch.setattr(settings.db, "pooled_bypass_rls", True)
    monkeypatch.setattr(db, "_bypass_role_checked", set())
    with pytest.raises(PermissionError, match="BYPASSRLS"):
        db.execute("SELECT 1")

    monkeypatch.setattr(db, "get_engine", lambda: _engine(_FakeConn(bypasses=True)))
    executed.clear()
    db.execute("SELECT 1")
    assert any("rolbypassrls" in stmt for stmt in executed)
    assert not any("bypass_rls'" in stmt for stmt in executed)


def test_db_fetch_df_distinguishes_schema_error_from_connectivity_error(monkeypatch: Any) -> None:
    from contextlib import contextmanager

    import pytest
    from sqlalchemy.exc import OperationalError, ProgrammingError

    from linearml_erp.core import data_access, db
    from linearml_erp.core.features.spec import FeatureSpec

    class _FakeConn:
        def execute(self, stmt: Any, params: Any = None) -> None:
            return None

    class _FakeEngine:
        @contextmanager
        def begin(self):
            yield _FakeConn()

    monkeypatch.setattr(db, "get_engine", lambda: _FakeEngine())

    def raise_programming(*_a: Any, **_k: Any) -> pd.DataFrame:
        raise ProgrammingError(
            "SELECT bad_col FROM sales", {}, Exception('column "bad_col" does not exist')
        )

    monkeypatch.setattr(db.pd, "read_sql", raise_programming)
    with pytest.raises(db.SchemaError):
        db.fetch_df("SELECT bad_col FROM sales")

    # Data access must NOT silently fall back to synthetic data on SQL schema drift.
    with pytest.raises(db.SchemaError):
        data_access.load_or_synthesize(
            sql="SELECT bad_col FROM sales",
            ctx=TenantCtx(tenant_id="t1", company_id="c1"),
            spec=FeatureSpec(id_cols=["id"], numeric=["x"], label="y"),
        )

    def raise_operational(*_a: Any, **_k: Any) -> pd.DataFrame:
        raise OperationalError("SELECT 1", {}, Exception("connection refused"))

    monkeypatch.setattr(db.pd, "read_sql", raise_operational)
    with pytest.raises(db.DatabaseUnavailable):
        db.fetch_df("SELECT 1")


def test_pooled_loads_name_the_missing_bypass_role_instead_of_an_empty_table(
    monkeypatch: Any,
) -> None:
    import pytest

    from linearml_erp.core import data_access
    from linearml_erp.core.features.spec import FeatureSpec

    settings = data_access.get_settings()
    monkeypatch.setattr(settings.db, "url", "postgresql+psycopg://localhost:5432/linearbits")
    monkeypatch.setattr(settings.db, "pooled_bypass_rls", False)
    monkeypatch.setattr(settings, "use_synthetic", False)

    def no_query(*_a: Any, **_k: Any) -> pd.DataFrame:
        raise AssertionError("a pooled read without the bypass role must not query")

    monkeypatch.setattr(data_access, "fetch_df", no_query)
    with pytest.raises(data_access.DatabaseUnavailable, match="BYPASSRLS"):
        data_access.load_or_synthesize(
            sql="SELECT id, x, y FROM sales",
            ctx=TenantCtx(),
            spec=FeatureSpec(id_cols=["id"], numeric=["x"], label="y"),
        )

    monkeypatch.setattr(data_access, "fetch_df", lambda *_a, **_k: pd.DataFrame())
    with pytest.raises(data_access.DatabaseUnavailable, match="No rows returned"):
        data_access.load_or_synthesize(
            sql="SELECT id, x, y FROM sales",
            ctx=TenantCtx(tenant_id="t1", company_id="c1"),
            spec=FeatureSpec(id_cols=["id"], numeric=["x"], label="y"),
        )
