"""ops.yield_prediction — manufacturing yield % per work order (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
SELECT sm.id::text                                                                        AS work_order_id,
       COALESCE(p.category_id, sm.raw_payload->>'product_line', 'default')                AS product_line,
       COALESCE(NULLIF(sm.raw_payload->>'input_quantity', '')::double precision, abs(sm.quantity))
                                                                                          AS input_qty,
       COALESCE(NULLIF(sm.raw_payload->>'machine_age_days', '')::double precision, 0)     AS machine_age,
       COALESCE(NULLIF(sm.raw_payload->>'temperature', '')::double precision, 0)          AS temp,
       COALESCE(NULLIF(sm.raw_payload->>'humidity', '')::double precision, 0)             AS humidity,
       COALESCE(NULLIF(sm.raw_payload->>'operator_experience_days', '')::double precision, 0)
                                                                                          AS operator_exp,
       CASE WHEN COALESCE(NULLIF(sm.raw_payload->>'input_quantity', '')::double precision, abs(sm.quantity)) > 0
            THEN COALESCE(NULLIF(sm.raw_payload->>'output_quantity', '')::double precision, abs(sm.quantity))
                 / COALESCE(NULLIF(sm.raw_payload->>'input_quantity', '')::double precision, abs(sm.quantity))
            ELSE 0 END                                                                    AS yield_pct
FROM stock_movements sm
LEFT JOIN products p
       ON p.id = sm.product_id
      AND p.tenant_id = sm.tenant_id
      AND p.company_id = sm.company_id
      AND p.deleted_at IS NULL
WHERE (CAST(:tenant_id AS uuid) IS NULL OR sm.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR sm.company_id = CAST(:company_id AS text))
  AND sm.deleted_at IS NULL
  AND sm.movement_type IN ('production', 'manufacturing')
"""

SPEC = FeatureSpec(
    id_cols=["work_order_id"],
    numeric=["input_qty", "machine_age", "temp", "humidity", "operator_exp"],
    categorical=["product_line"],
    label="yield_pct",
    cardinality={"product_line": 10},
)


@register
class YieldPrediction(TabularSupervisedTask):
    name: ClassVar[str] = "ops.yield_prediction"
    domain: ClassVar[str] = "ops"
    title: ClassVar[str] = "Manufacturing yield"
    description: ClassVar[str] = "Predict production yield to reduce waste and rework."
    output_target: ClassVar[str] = "erp.ml_predictions"

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=18, batch_size=256)
