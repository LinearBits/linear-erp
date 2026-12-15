"""customer.ltv — predicted customer lifetime value (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

# Schema note: customer_category stands in for segment; monetary uses
# total on completed sales; the sale time is sale_date (fallback created_at).
SQL = """
SELECT c.id::text                                                     AS customer_id,
       COALESCE(c.customer_category, 'unknown')                       AS segment,
       COALESCE(now()::date - max(COALESCE(s.sale_date, s.created_at))::date, 999) AS recency_days,
       count(s.id)                                                    AS frequency,
       COALESCE(avg(s.total), 0)                                      AS avg_order_value,
       COALESCE(max(COALESCE(s.sale_date, s.created_at))::date
                - min(COALESCE(s.sale_date, s.created_at))::date, 0)  AS tenure_days,
       COALESCE(sum(s.total), 0)                                      AS ltv
FROM customers c
LEFT JOIN sales s
       ON s.customer_id = c.id
      AND s.tenant_id = c.tenant_id
      AND s.company_id = c.company_id
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
GROUP BY c.id, c.customer_category
"""

SPEC = FeatureSpec(
    id_cols=["customer_id"],
    numeric=["recency_days", "frequency", "avg_order_value", "tenure_days"],
    categorical=["segment"],
    label="ltv",
    cardinality={"segment": 5},
)


@register
class LTV(TabularSupervisedTask):
    name: ClassVar[str] = "customer.ltv"
    domain: ClassVar[str] = "customer"
    title: ClassVar[str] = "Customer lifetime value"
    description: ClassVar[str] = "Predict expected future value of each customer."
    output_target: ClassVar[str] = "customer_segments"

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)
