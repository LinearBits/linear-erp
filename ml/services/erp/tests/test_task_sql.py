"""Static guards for task SQL — locks in two regressions we actually hit.

1. **Real ERP columns.** Mature tasks were rewritten against the live schema;
   assert they don't drift back to columns that don't exist
   (``total_amount``, ``location_id``, ``c.segment``, ``c.region``).
2. **SQLAlchemy-safe bind params.** ``:param::text`` is *not* detected as a bind
   by ``text()`` and leaks a literal ``:param`` to psycopg. The fix is
   ``CAST(:param AS text)``; this test fails if the broken ``:param::`` form is
   reintroduced in *any* task.

Pure string/parse checks — no database required.
"""

from __future__ import annotations

import os
import re
import uuid

import pytest
from sqlalchemy import text
from sqlalchemy.dialects import postgresql

from linearml_erp.core.maturity import MATURE_TASKS
from linearml_erp.core.registry_tasks import all_tasks

# Column references that were wrong and must not come back.
FORBIDDEN_COLUMNS = (
    "total_amount",
    "location_id",
    "c.segment",
    "c.region",
    "s.sold_at",
    "s.grand_total",
    "e.hired_at",
    "e.has_left",
    "e.last_promoted_at",
    "sl.safety_stock",
    "b.quantity_remaining",
    "b.initial_quantity",
    "ph.effective_date",
    "pr.promo_type",
    "cs.cash_variance",
    "p.unit_cost",
    "t.queue_index",
    "resume_text",
    "c.avg_spend",
    "e.category_index",
)

# A bind name directly followed by ``::`` — the form text() fails to parse.
_BROKEN_BIND_CAST = re.compile(r":\w+::")
# Uncast :tenant_id / :company_id (breaks typed Postgres NULL/uuid comparisons).
_UNCAST_SCOPE_BIND = re.compile(r"(?<!CAST\():(tenant_id|company_id)\b")
_CTE_RE = re.compile(
    r"(?:WITH|,)\s*([a-zA-Z_][a-zA-Z0-9_]*)\s+AS\s*\((.*?)\)\s*(?:,|SELECT)",
    re.S | re.I,
)
_CTE_BASE_TABLES = frozenset(
    {
        "sales",
        "returns",
        "sales_orders",
        "stock_movements",
        "stock_adjustments",
        "attendance",
        "performance_reviews",
        "expenses",
        "payments",
        "purchase_orders",
        "purchase_order_items",
        "customer_interactions",
        "sale_items",
        "sale_promotion_claims",
    }
)


def _sql_for(name: str) -> str:
    return getattr(all_tasks()[name], "sql", "") or ""


def _all_queries_for(name: str) -> list[tuple[str, str]]:
    cls = all_tasks()[name]
    out: list[tuple[str, str]] = []
    for attr in ("sql", "scoring_sql"):
        q = getattr(cls, attr, "") or ""
        if q.strip():
            out.append((attr, q))
    return out


@pytest.mark.parametrize("name", MATURE_TASKS)
def test_mature_have_nonempty_sql(name: str) -> None:
    assert _sql_for(name).strip(), f"{name} is missing SQL"


@pytest.mark.parametrize("name", MATURE_TASKS)
def test_mature_avoid_legacy_columns(name: str) -> None:
    for attr, sql in _all_queries_for(name):
        for bad in FORBIDDEN_COLUMNS:
            assert bad not in sql, f"{name}.{attr} SQL references non-existent column '{bad}'"


@pytest.mark.parametrize("name", sorted(all_tasks()))
def test_all_tasks_avoid_legacy_columns(name: str) -> None:
    """Scaffold tasks (staffing, reorder, next_best_offer, …) must not revive dead columns."""
    for attr, sql in _all_queries_for(name):
        for bad in FORBIDDEN_COLUMNS:
            assert bad not in sql, f"{name}.{attr} SQL references non-existent column '{bad}'"


@pytest.mark.parametrize("name", sorted(all_tasks()))
def test_all_task_binds_are_detected_by_sqlalchemy(name: str) -> None:
    """tenant_id/company_id must register as real typed CAST binds (not leak to the driver)."""
    for attr, sql in _all_queries_for(name):
        binds = set(text(sql)._bindparams)
        assert {"tenant_id", "company_id"} <= binds, (
            f"{name}.{attr} tenant/company binds not detected by text(): {sorted(binds)}"
        )
        assert not _UNCAST_SCOPE_BIND.search(sql), (
            f"{name}.{attr} uses uncast :tenant_id/:company_id bind"
        )


@pytest.mark.parametrize("name", sorted(all_tasks()))
def test_ctes_push_tenant_and_company_filters(name: str) -> None:
    """Every CTE querying a tenant-scoped ERP table must push tenant_id and company_id."""
    for attr, sql in _all_queries_for(name):
        cleaned = re.sub(r"EXTRACT\s*\(\s*[A-Z_]+\s+FROM\b", "EXTRACT(", sql, flags=re.I)
        for cte_match in _CTE_RE.finditer(cleaned):
            cte_name, cte_body = cte_match.group(1), cte_match.group(2)
            referenced = {
                m.group(1).lower()
                for m in re.finditer(r"\b(?:FROM|JOIN)\s+([a-zA-Z_][a-zA-Z0-9_]*)", cte_body, re.I)
            }
            if referenced & _CTE_BASE_TABLES:
                assert ":tenant_id" in cte_body and ":company_id" in cte_body, (
                    f"{name}.{attr} CTE '{cte_name}' scans {sorted(referenced & _CTE_BASE_TABLES)} "
                    "without tenant_id/company_id predicates"
                )


def test_no_task_uses_broken_bind_cast() -> None:
    """No task anywhere may use the ``:param::type`` bind-cast that leaks."""
    offenders = sorted(
        f"{n}.{attr}"
        for n in all_tasks()
        for attr, sql in _all_queries_for(n)
        if _BROKEN_BIND_CAST.search(sql)
    )
    assert not offenders, f"tasks reintroduced the ':param::' bind-cast: {offenders}"


def test_stockout_compares_a_stock_level_with_its_own_demand() -> None:
    sql = " ".join(_sql_for("forecasting.stockout_prediction").split())
    assert "GROUP BY sm.product_id, sm.product_variant_id, sm.warehouse_id" in sql
    assert "d.product_variant_id IS NOT DISTINCT FROM sl.product_variant_id" in sql
    assert "d.warehouse_id IS NOT DISTINCT FROM sl.warehouse_id" in sql


def test_lead_scoring_features_leave_out_the_status_the_label_is_read_from() -> None:
    task = all_tasks()["customer.lead_scoring"]
    assert "stage" not in task.spec.all_features()
    before_label = task.sql.split("AS deal_value")[0]
    assert "q.status" not in before_label


def test_cashflow_sums_amounts_in_the_company_currency() -> None:
    sql = " ".join(_sql_for("forecasting.cashflow_forecast").split())
    assert "THEN p.exchange_rate" in sql
    assert "FROM exchange_rates r" in sql
    assert "CASE WHEN bool_and(net IS NOT NULL) THEN sum(net) END AS y" in sql


@pytest.mark.skipif(
    not os.getenv("INTEGRATION_DATABASE_URL"),
    reason="requires INTEGRATION_DATABASE_URL pointing at a migrated ERP Postgres database",
)
@pytest.mark.parametrize("name", MATURE_TASKS)
def test_mature_task_sql_explains_on_postgres(name: str) -> None:
    """Every mature task's SQL must compile and EXPLAIN cleanly against the live erp schema."""
    import psycopg

    dsn = os.environ["INTEGRATION_DATABASE_URL"].replace("postgresql+psycopg://", "postgresql://")
    dialect = postgresql.dialect(paramstyle="pyformat")
    queries = _all_queries_for(name)
    assert queries, f"{name} is marked mature but defines no SQL query"
    with psycopg.connect(dsn) as conn:
        for _attr, sql in queries:
            compiled = str(text(sql).compile(dialect=dialect))
            with conn.transaction(), conn.cursor() as cur:
                cur.execute("SET LOCAL search_path TO erp, public")
                cur.execute(
                    "EXPLAIN " + compiled,
                    {"tenant_id": str(uuid.uuid4()), "company_id": "company-check"},
                )
