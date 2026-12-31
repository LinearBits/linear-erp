"""nlp.auto_categorization — auto-assign a category from free text (multiclass)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TextClassifierTask

# Fallback only when the loaded frame is empty / unlabeled; live runs derive
# num_classes from data cardinality (see TextClassifierTask._resolve_num_classes).
N_CATEGORIES = 8

SQL = """
SELECT e.id::text AS expense_id,
       COALESCE(e.description, '') || ' ' || COALESCE(e.raw_payload->>'vendor_name', '')
           AS description,
       COALESCE(NULLIF(e.category, ''), 'uncategorized') AS category
FROM expenses e
WHERE (CAST(:tenant_id AS uuid) IS NULL OR e.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR e.company_id = CAST(:company_id AS text))
  AND e.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["expense_id"],
    text=["description"],
    label="category",
    cardinality={"category": N_CATEGORIES},
)


@register
class AutoCategorization(TextClassifierTask):
    name: ClassVar[str] = "nlp.auto_categorization"
    domain: ClassVar[str] = "nlp"
    title: ClassVar[str] = "Auto categorization"
    description: ClassVar[str] = "Auto-assign GL/product categories from free-text descriptions."
    output_target: ClassVar[str] = "ai_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "multiclass"
    num_classes: ClassVar[int] = N_CATEGORIES  # fallback if frame has no labels
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=10, batch_size=128)
