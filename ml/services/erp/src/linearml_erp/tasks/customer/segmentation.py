"""customer.segmentation — RFM clustering (autoencoder + KMeans).

Writes segment labels back into ``customers.ai_segment*`` via the opt-in adapter.
"""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import ClusteringTask

# Schema note: RFM over completed sales; monetary uses total and the sale
# time is sale_date (fallback created_at).
SQL = """
SELECT c.id::text                                                     AS customer_id,
       COALESCE(now()::date - max(COALESCE(s.sale_date, s.created_at))::date, 999) AS recency_days,
       count(s.id)                                                    AS frequency,
       COALESCE(sum(s.total), 0)                                      AS monetary,
       COALESCE(avg(s.total), 0)                                      AS avg_order_value,
       COALESCE(max(COALESCE(s.sale_date, s.created_at))::date
                - min(COALESCE(s.sale_date, s.created_at))::date, 0)  AS tenure_days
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
GROUP BY c.id
"""

SPEC = FeatureSpec(
    id_cols=["customer_id"],
    numeric=["recency_days", "frequency", "monetary", "avg_order_value", "tenure_days"],
)


@register
class Segmentation(ClusteringTask):
    name: ClassVar[str] = "customer.segmentation"
    domain: ClassVar[str] = "customer"
    title: ClassVar[str] = "Customer segmentation"
    description: ClassVar[str] = "Cluster customers by RFM into behavioural segments."
    output_target: ClassVar[str] = "customers.ai_segment*"

    n_clusters: ClassVar[int] = 6
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=25, batch_size=256)
