"""Source-safe product embeddings for ``nlp.semantic_search``."""

from __future__ import annotations

import pandas as pd
from linearml_core.embeddings import HASH_SPACE
from sqlalchemy import text

from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.tasks.nlp.semantic_search import SQL, SemanticSearch


def test_semantic_search_only_selects_writable_products() -> None:
    assert "FROM products" in SQL
    assert "AS product_id" in SQL
    assert "data_knowledge_base_local" not in SQL
    assert "UNION" not in SQL
    assert {"tenant_id", "company_id"} <= set(text(SQL)._bindparams)
    assert SemanticSearch.spec.id_cols == ["product_id"]


def test_semantic_search_preserves_product_id_and_hash_space() -> None:
    task = SemanticSearch()
    frame = pd.DataFrame({"product_id": ["p1"], "content": ["stainless steel water bottle"]})
    ds = Dataset(frame=frame, spec=task.spec, kind="text")
    model = task.build_model(
        ds,
        TaskConfig(params={"embedding_engine": "hashing"}),
    )
    preds = task.predict(model, ds)

    assert preds.frame["product_id"].tolist() == ["p1"]
    assert preds.frame["embedding_model"].iloc[0] == HASH_SPACE.id
    assert preds.frame["embedding_engine"].iloc[0] == "hashing"
