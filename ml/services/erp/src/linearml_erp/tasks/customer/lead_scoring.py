"""customer.lead_scoring — probability a lead converts (classifier)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

# The quotation's status is left out of the features: the label is read from it.
# Interactions are strictly capped at ci.created_at <= q.created_at and
# wall-clock age (now() - q.created_at) is replaced with creation-time validity.
SQL = """
SELECT q.id::text                                                           AS lead_id,
       COALESCE(ci.primary_channel, 'direct')                               AS source,
       COALESCE(GREATEST(0, q.valid_until::date - q.created_at::date), 0)   AS quote_validity_days,
       COALESCE(ci.num_activities, 0)                                       AS num_activities,
       COALESCE(ci.num_emails, 0)                                           AS num_emails,
       COALESCE(q.total, 0)                                                 AS deal_value,
       (q.sales_order_id IS NOT NULL OR q.status IN ('accepted', 'converted'))::int AS converted
FROM quotations q
LEFT JOIN LATERAL (
    SELECT count(*) AS num_activities,
           count(*) FILTER (WHERE ci.channel = 'email') AS num_emails,
           min(ci.channel) AS primary_channel
    FROM customer_interactions ci
    WHERE ci.tenant_id = q.tenant_id
      AND ci.company_id = q.company_id
      AND ci.customer_target_id = q.customer_id
      AND ci.deleted_at IS NULL
      AND ci.customer_target_id IS NOT NULL
      AND ci.created_at <= q.created_at
      AND (CAST(:tenant_id AS uuid) IS NULL OR ci.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR ci.company_id = CAST(:company_id AS text))
) ci ON true
WHERE (CAST(:tenant_id AS uuid) IS NULL OR q.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR q.company_id = CAST(:company_id AS text))
  AND q.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["lead_id"],
    numeric=["quote_validity_days", "num_activities", "num_emails", "deal_value"],
    categorical=["source"],
    label="converted",
    cardinality={"source": 6},
)


@register
class LeadScoring(TabularSupervisedTask):
    name: ClassVar[str] = "customer.lead_scoring"
    domain: ClassVar[str] = "customer"
    title: ClassVar[str] = "Lead scoring"
    description: ClassVar[str] = "Rank sales leads by conversion probability."
    output_target: ClassVar[str] = "ai_predictions"
    definition_version: ClassVar[int] = 3

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=15, batch_size=256)
