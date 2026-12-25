"""recommendations.personalized_recs — customer -> product retrieval (TFRS)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import RetrievalTask

SQL = """
SELECT s.customer_id::text AS user_id,
       si.product_id::text AS item_id
FROM sale_items si
JOIN sales s
  ON s.id = si.sale_id
 AND s.tenant_id = si.tenant_id
 AND s.company_id = si.company_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
  AND s.status = 'completed'
  AND COALESCE(s.voided, false) = false
  AND s.deleted_at IS NULL
  AND si.deleted_at IS NULL
  AND s.customer_id IS NOT NULL
  AND si.product_id IS NOT NULL
"""


@register
class PersonalizedRecs(RetrievalTask):
    name: ClassVar[str] = "recommendations.personalized_recs"
    domain: ClassVar[str] = "recommendations"
    title: ClassVar[str] = "Personalized recommendations"
    description: ClassVar[str] = "Per-customer product recommendations from purchase history."
    output_target: ClassVar[str] = "erp.ml_recommendations"

    user_col: ClassVar[str] = "user_id"
    item_col: ClassVar[str] = "item_id"
    top_k: ClassVar[int] = 12
    sql: ClassVar[str] = SQL
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=6, batch_size=1024)
