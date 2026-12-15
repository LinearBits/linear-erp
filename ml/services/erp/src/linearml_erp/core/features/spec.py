"""FeatureSpec — a declarative description of a task's feature columns.

Task modules declare a ``FeatureSpec`` once; the model archetypes use it to
build preprocessing layers, and the synthetic generator uses it to fabricate
sample data so everything runs without the ERP database.
"""

from __future__ import annotations

from pydantic import BaseModel, Field


class FeatureSpec(BaseModel):
    numeric: list[str] = Field(default_factory=list)
    categorical: list[str] = Field(default_factory=list)
    text: list[str] = Field(default_factory=list)
    label: str | None = None
    id_cols: list[str] = Field(default_factory=list)
    # Optional as-of / event date for chronological train/val/test splits.
    # Not used as a model input unless also listed under numeric/categorical.
    date_col: str | None = None
    # Optional vocab-size hints for categorical columns (used for synthetic data
    # and embedding-dimension defaults).
    cardinality: dict[str, int] = Field(default_factory=dict)

    def all_features(self) -> list[str]:
        return [*self.numeric, *self.categorical, *self.text]

    def required_columns(self) -> list[str]:
        cols = [*self.id_cols, *self.all_features()]
        if self.label:
            cols.append(self.label)
        # de-dupe, keep order
        seen: set[str] = set()
        out: list[str] = []
        for c in cols:
            if c not in seen:
                seen.add(c)
                out.append(c)
        return out
