"""customer.churn — probability a customer churns (TFDF/DNN classifier)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask
from linearml_erp.core.tenancy import TenantCtx

# Temporal label: as-of T = now - 90d. Features use sales/returns with
# event_time <= T; label = no completed purchase in (T, T+90d].
# Schema note: customers has no segment/region columns; customer_category and
# country are the closest categorical signals. Sale time is sale_date (fallback
# created_at) and sale amount is total.
SQL = """
WITH bounds AS (
    SELECT (now() - interval '90 days')::timestamp AS as_of,
           now()::timestamp AS label_end
),
feat_sales AS (
    SELECT s.customer_id,
           COALESCE(s.sale_date, s.created_at) AS event_at,
           s.total,
           s.id
    FROM sales s
    CROSS JOIN bounds b
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
      AND COALESCE(s.sale_date, s.created_at) <= b.as_of
),
feat_returns AS (
    SELECT r.customer_id, count(r.id) AS returns_count
    FROM returns r
    CROSS JOIN bounds b
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR r.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR r.company_id = CAST(:company_id AS text))
      AND COALESCE(r.voided, false) = false
      AND r.deleted_at IS NULL
      AND COALESCE(r.return_date, r.created_at) <= b.as_of
    GROUP BY r.customer_id
),
label_sales AS (
    SELECT s.customer_id, count(s.id) AS purchases_in_horizon
    FROM sales s
    CROSS JOIN bounds b
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
      AND COALESCE(s.sale_date, s.created_at) > b.as_of
      AND COALESCE(s.sale_date, s.created_at) <= b.label_end
    GROUP BY s.customer_id
)
SELECT c.id::text                                                     AS customer_id,
       COALESCE(c.customer_category, 'unknown')                       AS segment,
       COALESCE(c.country, 'unknown')                                 AS region,
       b.as_of::date                                                  AS as_of,
       COALESCE(b.as_of::date - max(fs.event_at)::date, 999)          AS recency_days,
       count(fs.id)                                                   AS frequency,
       COALESCE(sum(fs.total), 0)                                     AS monetary,
       COALESCE(avg(fs.total), 0)                                     AS avg_order_value,
       COALESCE(max(fs.event_at)::date - min(fs.event_at)::date, 0)   AS tenure_days,
       COALESCE(fr.returns_count, 0)                                  AS returns_count,
       (COALESCE(ls.purchases_in_horizon, 0) = 0)::int                AS churned
FROM customers c
CROSS JOIN bounds b
LEFT JOIN feat_sales fs ON fs.customer_id = c.id
LEFT JOIN feat_returns fr ON fr.customer_id = c.id
LEFT JOIN label_sales ls ON ls.customer_id = c.id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
GROUP BY c.id, c.customer_category, c.country, b.as_of, fr.returns_count, ls.purchases_in_horizon
"""

# Production scoring uses every event available now and deliberately has no
# future-derived label. Keep its feature names identical to the training view.
SCORING_SQL = """
WITH feat_sales AS (
    SELECT s.customer_id,
           COALESCE(s.sale_date, s.created_at) AS event_at,
           s.total,
           s.id
    FROM sales s
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
      AND COALESCE(s.sale_date, s.created_at) <= now()
),
feat_returns AS (
    SELECT r.customer_id, count(r.id) AS returns_count
    FROM returns r
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR r.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR r.company_id = CAST(:company_id AS text))
      AND COALESCE(r.voided, false) = false
      AND r.deleted_at IS NULL
      AND COALESCE(r.return_date, r.created_at) <= now()
    GROUP BY r.customer_id
)
SELECT c.id::text                                                     AS customer_id,
       COALESCE(c.customer_category, 'unknown')                       AS segment,
       COALESCE(c.country, 'unknown')                                 AS region,
       now()::date                                                    AS as_of,
       COALESCE(now()::date - max(fs.event_at)::date, 999)            AS recency_days,
       count(fs.id)                                                   AS frequency,
       COALESCE(sum(fs.total), 0)                                     AS monetary,
       COALESCE(avg(fs.total), 0)                                     AS avg_order_value,
       COALESCE(max(fs.event_at)::date - min(fs.event_at)::date, 0)   AS tenure_days,
       COALESCE(fr.returns_count, 0)                                  AS returns_count
FROM customers c
LEFT JOIN feat_sales fs ON fs.customer_id = c.id
LEFT JOIN feat_returns fr ON fr.customer_id = c.id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
GROUP BY c.id, c.customer_category, c.country, fr.returns_count
"""

SPEC = FeatureSpec(
    id_cols=["customer_id"],
    numeric=[
        "recency_days",
        "frequency",
        "monetary",
        "avg_order_value",
        "tenure_days",
        "returns_count",
    ],
    categorical=["segment", "region"],
    label="churned",
    date_col="as_of",
    cardinality={"segment": 5, "region": 8},
)
SCORING_SPEC = SPEC.model_copy(update={"label": None})


@register
class Churn(TabularSupervisedTask):
    name: ClassVar[str] = "customer.churn"
    domain: ClassVar[str] = "customer"
    title: ClassVar[str] = "Customer churn"
    description: ClassVar[str] = "Predict likelihood a customer stops purchasing."
    output_target: ClassVar[str] = "ai_predictions"

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    scoring_sql: ClassVar[str] = SCORING_SQL
    scoring_spec: ClassVar[FeatureSpec] = SCORING_SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=15, batch_size=256)

    def prepare_scoring_data(self, ctx: TenantCtx) -> Dataset:
        from linearml_erp.core.data_access import load_or_synthesize

        frame = load_or_synthesize(
            sql=self.scoring_sql,
            ctx=ctx,
            spec=self.scoring_spec,
            kind="none",
            n_rows=self.synth_rows,
            seed=self.default_config.seed,
        )
        return Dataset(frame=frame, spec=self.scoring_spec, kind="tabular")
