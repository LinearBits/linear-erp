"""ops.predictive_maintenance — asset failure within horizon (classifier)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

# Schema note: fixed_assets has no dedicated failure event log; normal
# retirements and disposals (e.g. supplier credits or replacements) are excluded
# from failure_30d unless status='failed', raw_payload.failed is true, or
# dispose_reason names a breakdown/failure.
SQL = """
SELECT a.id::text AS asset_id,
       COALESCE(a.category, 'unknown') AS asset_type,
       GREATEST(
           0,
           LEAST(now()::date, COALESCE(a.disposed_at, now())::date)
           - COALESCE(a.acquired_at, a.purchase_date, a.created_at)::date
       ) AS age_days,
       COALESCE(NULLIF(a.raw_payload->>'usage_hours', '')::double precision, 0) AS usage_hours,
       COALESCE(NULLIF(a.raw_payload->>'cycles_since_service', '')::double precision, 0)
           AS cycles_since_service,
       COALESCE(NULLIF(a.raw_payload->>'avg_temp', '')::double precision, 0) AS avg_temp,
       COALESCE(NULLIF(a.raw_payload->>'error_count', '')::int, 0) AS error_count,
       (
           a.status = 'failed'
           OR COALESCE(a.raw_payload->>'failed', '') IN ('true', '1')
           OR lower(COALESCE(a.dispose_reason, '')) ~ '(fail|broken|damage|defect|fault|scrap)'
       )::int AS failure_30d
FROM fixed_assets a
WHERE (CAST(:tenant_id AS uuid) IS NULL OR a.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR a.company_id = CAST(:company_id AS text))
  AND a.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["asset_id"],
    numeric=["age_days", "usage_hours", "cycles_since_service", "avg_temp", "error_count"],
    categorical=["asset_type"],
    label="failure_30d",
    cardinality={"asset_type": 8},
)


@register
class PredictiveMaintenance(TabularSupervisedTask):
    name: ClassVar[str] = "ops.predictive_maintenance"
    domain: ClassVar[str] = "ops"
    title: ClassVar[str] = "Predictive maintenance"
    description: ClassVar[str] = "Predict asset failure within the next maintenance horizon."
    output_target: ClassVar[str] = "ai_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=18, batch_size=256)
