"""nlp.ticket_triage — route support tickets to a queue (multiclass text)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TextClassifierTask

# Fallback only when the loaded frame is empty / unlabeled; live runs derive
# num_classes from data cardinality (see TextClassifierTask._resolve_num_classes).
N_QUEUES = 6

SQL = """
SELECT t.id::text AS ticket_id,
       COALESCE(t.subject, '') || ' ' || COALESCE(t.description, '') AS text,
       COALESCE(NULLIF(t.kind, ''), 'general') AS category
FROM tickets t
WHERE (CAST(:tenant_id AS uuid) IS NULL OR t.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR t.company_id = CAST(:company_id AS text))
  AND COALESCE(t.archived, false) = false
  AND COALESCE(t.voided, false) = false
"""

SPEC = FeatureSpec(
    id_cols=["ticket_id"], text=["text"], label="category", cardinality={"category": N_QUEUES}
)


@register
class TicketTriage(TextClassifierTask):
    name: ClassVar[str] = "nlp.ticket_triage"
    domain: ClassVar[str] = "nlp"
    title: ClassVar[str] = "Support ticket triage"
    description: ClassVar[str] = "Classify tickets into the right support queue."
    output_target: ClassVar[str] = "ai_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "multiclass"
    num_classes: ClassVar[int] = N_QUEUES  # fallback if frame has no labels
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=10, batch_size=128)
