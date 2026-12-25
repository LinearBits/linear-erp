"""nlp.sentiment — customer feedback sentiment (text classifier)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TextClassifierTask

# Binary labels: >=4 positive, <=2 negative; drop null and neutral (3) ratings.
SQL = """
SELECT id::text AS response_id,
       COALESCE(csat_comment, description, '') AS text,
       CASE WHEN COALESCE(csat, rating) >= 4 THEN 1 ELSE 0 END AS sentiment
FROM tickets
WHERE (CAST(:tenant_id AS uuid) IS NULL OR tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR company_id = CAST(:company_id AS text))
  AND COALESCE(archived, false) = false
  AND COALESCE(voided, false) = false
  AND COALESCE(csat_comment, description) IS NOT NULL
  AND COALESCE(csat, rating) IS NOT NULL
  AND (COALESCE(csat, rating) >= 4 OR COALESCE(csat, rating) <= 2)
"""

SPEC = FeatureSpec(id_cols=["response_id"], text=["text"], label="sentiment")


@register
class Sentiment(TextClassifierTask):
    name: ClassVar[str] = "nlp.sentiment"
    domain: ClassVar[str] = "nlp"
    title: ClassVar[str] = "Sentiment analysis"
    description: ClassVar[str] = "Classify customer feedback as positive or negative."
    output_target: ClassVar[str] = "erp.ml_predictions"

    objective: ClassVar[str] = "binary"
    num_classes: ClassVar[int] = 2
    class_labels: ClassVar[tuple[str, ...]] = ("negative", "positive")
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=8, batch_size=128)
