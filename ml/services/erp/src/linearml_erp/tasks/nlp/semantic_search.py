"""Product embeddings for pgvector similarity search."""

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
SELECT id::text AS product_id,
       COALESCE(name, '') || ' ' || COALESCE(description, '') AS content
FROM products
WHERE (CAST(:tenant_id AS uuid) IS NULL OR tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR company_id = CAST(:company_id AS text))
  AND deleted_at IS NULL
  AND length(COALESCE(name, '') || ' ' || COALESCE(description, '')) > 3
"""

SPEC = FeatureSpec(id_cols=["product_id"], text=["content"])

MINILM_NAME = PAD_TEXT_SPACE.id
MINILM_DIM = PAD_TEXT_SPACE.dim
HASH_NAME = HASH_SPACE.id
_ARTIFACT_NAME = "minilm.json"


@register
class SemanticSearch(TextEmbeddingTask):
    name: ClassVar[str] = "nlp.semantic_search"
    domain: ClassVar[str] = "nlp"
    title: ClassVar[str] = "Semantic search embeddings"
    description: ClassVar[str] = "Embed products with shared MiniLM (384-d) for pgvector search."
    output_target: ClassVar[str] = "pgvector"

    dim: ClassVar[int] = MINILM_DIM
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=1, batch_size=256)

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        return ERPTextEmbedder.from_task_config(cfg)

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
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
