"""ops.delivery_eta — predicted delivery time in minutes (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
SELECT so.id::text                                                                        AS stop_id,
       COALESCE(so.raw_payload->>'vehicle_type', so.order_type, 'standard')               AS vehicle_type,
       COALESCE(NULLIF(so.raw_payload->>'distance_km', '')::double precision, 0)          AS distance_km,
       COALESCE(NULLIF(so.raw_payload->>'num_stops', '')::int, 1)                         AS num_stops,
       COALESCE(NULLIF(so.raw_payload->>'weight_kg', '')::double precision, 0)            AS weight_kg,
       EXTRACT(HOUR FROM COALESCE(so.ordered_at, so.order_date, so.created_at))           AS hour_of_day,
       COALESCE(NULLIF(so.raw_payload->>'traffic_index', '')::double precision, 1.0)      AS traffic_index,
       EXTRACT(EPOCH FROM (so.delivery_date - COALESCE(so.ordered_at, so.order_date, so.created_at))) / 60.0
                                                                                          AS eta_minutes
FROM sales_orders so
WHERE (CAST(:tenant_id AS uuid) IS NULL OR so.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR so.company_id = CAST(:company_id AS text))
  AND so.deleted_at IS NULL
  AND COALESCE(so.voided, false) = false
  AND so.delivery_date IS NOT NULL
"""

SPEC = FeatureSpec(
    id_cols=["stop_id"],
    numeric=["distance_km", "num_stops", "weight_kg", "hour_of_day", "traffic_index"],
    categorical=["vehicle_type"],
    label="eta_minutes",
    cardinality={"vehicle_type": 5},
)


@register
class DeliveryETA(TabularSupervisedTask):
    name: ClassVar[str] = "ops.delivery_eta"
    domain: ClassVar[str] = "ops"
    title: ClassVar[str] = "Delivery ETA"
    description: ClassVar[str] = "Predict delivery time per stop (needs geocoding upstream)."
    output_target: ClassVar[str] = "erp.ml_predictions"

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=18, batch_size=256)
