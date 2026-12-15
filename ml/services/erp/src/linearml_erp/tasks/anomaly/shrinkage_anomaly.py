"""anomaly.shrinkage_anomaly — inventory shrinkage anomaly detection."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import AnomalyTask

SQL = """
WITH adj AS (
    SELECT sa.product_id,
           count(*) AS adjustment_count
    FROM stock_adjustments sa
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR sa.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR sa.company_id = CAST(:company_id AS text))
      AND sa.deleted_at IS NULL
    GROUP BY sa.product_id
)
SELECT sci.id::text                                                                  AS count_id,
       COALESCE(sci.expected_quantity, 0)                                            AS expected_qty,
       COALESCE(sci.counted_quantity, 0)                                             AS counted_qty,
       (COALESCE(sci.expected_quantity, 0) - COALESCE(sci.counted_quantity, 0))      AS variance_qty,
       (COALESCE(sci.expected_quantity, 0) - COALESCE(sci.counted_quantity, 0))
         * COALESCE(p.cost_price, 0)                                                 AS variance_value,
       COALESCE(adj.adjustment_count, 0)                                             AS adjustment_count
FROM stock_count_items sci
JOIN stock_counts sc
  ON sc.id = sci.stock_count_id
 AND sc.tenant_id = sci.tenant_id
 AND sc.company_id = sci.company_id
 AND sc.deleted_at IS NULL
JOIN products p
  ON p.id = sci.product_id
 AND p.tenant_id = sci.tenant_id
 AND p.company_id = sci.company_id
 AND p.deleted_at IS NULL
LEFT JOIN adj ON adj.product_id = sci.product_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR sci.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR sci.company_id = CAST(:company_id AS text))
  AND sci.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["count_id"],
    numeric=["expected_qty", "counted_qty", "variance_qty", "variance_value", "adjustment_count"],
)


@register
class ShrinkageAnomaly(AnomalyTask):
    name: ClassVar[str] = "anomaly.shrinkage_anomaly"
    domain: ClassVar[str] = "anomaly"
    title: ClassVar[str] = "Inventory shrinkage anomaly"
    description: ClassVar[str] = "Flag stock counts with abnormal shrinkage vs expected."
    output_target: ClassVar[str] = "ai_predictions"

    quantile: ClassVar[float] = 0.98
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=25, batch_size=128)
