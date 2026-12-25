"""people.resume_matching — MiniLM embeddings for candidate matching.

Uses the shared open MiniLM space (pad ``text_embed`` / sentence-transformers
``all-MiniLM-L6-v2``, 384-d). This is intentionally separate from Go pad's
OpenAI ``text-embedding-3-small`` resume-chunk space until a later migration.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any, ClassVar

from linearml_core.embeddings import HASH_SPACE, PAD_TEXT_SPACE

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.task_types import TextEmbeddingTask
from linearml_erp.core.text_embeddings import ERPTextEmbedder

SQL = """
SELECT id::text AS document_id, doc_type, content
FROM (
    SELECT id,
           'resume'::text AS doc_type,
           COALESCE(name, '') || ' ' || COALESCE(description, '') AS content
    FROM job_applications
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR company_id = CAST(:company_id AS text))
      AND COALESCE(archived, false) = false
      AND COALESCE(voided, false) = false
    UNION ALL
    SELECT id,
           'job'::text AS doc_type,
           COALESCE(name, '') || ' ' || COALESCE(description, '') AS content
    FROM job_postings
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR company_id = CAST(:company_id AS text))
      AND COALESCE(archived, false) = false
      AND COALESCE(voided, false) = false
) src
WHERE length(trim(content)) > 3
"""

SPEC = FeatureSpec(id_cols=["document_id", "doc_type"], text=["content"])

MINILM_NAME = PAD_TEXT_SPACE.id
MINILM_DIM = PAD_TEXT_SPACE.dim
HASH_NAME = HASH_SPACE.id
_ARTIFACT_NAME = "minilm.json"


@register
class ResumeMatching(TextEmbeddingTask):
    name: ClassVar[str] = "people.resume_matching"
    domain: ClassVar[str] = "people"
    title: ClassVar[str] = "Resume matching"
    description: ClassVar[str] = (
        "Embed resumes and job postings with shared MiniLM (384-d) for semantic matching."
    )
    output_target: ClassVar[str] = "erp.ml_predictions"

    dim: ClassVar[int] = MINILM_DIM
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=1, batch_size=256)

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        return ERPTextEmbedder.from_task_config(cfg)

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        # Stateless embedder — smoke a few rows so missing extras surface early.
        texts = ds.frame[ds.spec.text[0]].astype(str).head(4).tolist()
        vecs = model.encode(texts)
        return model, {
            "n_docs": float(len(ds.frame)),
            "dim": float(vecs.shape[1]),
            "engine": 1.0 if model.engine == "sentence-transformers" else 0.0,
        }

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        texts = ds.frame[ds.spec.text[0]].astype(str).tolist()
        vecs = model.encode(texts)
        out = ds.frame[ds.spec.id_cols].copy()
        out["embedding"] = [json.dumps([round(float(v), 6) for v in row]) for row in vecs]
        for column, value in model.prediction_metadata().items():
            out[column] = value
        return Predictions(out, self.name, value_col="embedding")

    def save_model(self, model: Any, path: Path) -> None:
        path.mkdir(parents=True, exist_ok=True)
        model.save(path / _ARTIFACT_NAME)

    def load_model(self, path: Path) -> Any:
        return ERPTextEmbedder.load(path / _ARTIFACT_NAME)
