"""Core data structures shared by every task."""

from __future__ import annotations

import math
from dataclasses import dataclass, field
from typing import Any, Literal, Self

import pandas as pd
from pydantic import BaseModel, Field, model_validator

from linearml_erp.core.features.spec import FeatureSpec

# Columns that imply a chronological holdout when present on the frame.
_TIME_COL_CANDIDATES = (
    "as_of",
    "as_of_date",
    "ds",
    "date",
    "event_date",
    "sold_at",
    "order_date",
)


class TaskConfig(BaseModel):
    """Common hyper-parameters. Archetype-specific extras go in ``params``."""

    epochs: int = 10
    batch_size: int = 256
    learning_rate: float = 1e-3
    val_split: float = 0.2
    test_split: float = 0.1
    seed: int = 42
    max_rows: int | None = None
    estimator: str | None = None
    cpu_threads: int = 1
    acceptance_min_metrics: dict[str, float] = Field(default_factory=dict)
    acceptance_max_metrics: dict[str, float] = Field(default_factory=dict)
    promotion_metric: str | None = None
    promotion_direction: Literal["maximize", "minimize"] = "maximize"
    promotion_min_delta: float = Field(default=0.0, ge=0.0)
    promotion_require_acceptance: bool = False
    promotion_require_test: bool = False
    params: dict[str, Any] = Field(default_factory=dict)

    @model_validator(mode="after")
    def _validate_promotion_policy(self) -> Self:
        overlap = set(self.acceptance_min_metrics) & set(self.acceptance_max_metrics)
        if overlap:
            raise ValueError(
                "acceptance metrics cannot have both minimum and maximum thresholds: "
                + ", ".join(sorted(overlap))
            )
        for name, threshold in {
            **self.acceptance_min_metrics,
            **self.acceptance_max_metrics,
        }.items():
            if not name.strip() or not math.isfinite(float(threshold)):
                raise ValueError("acceptance metric names and thresholds must be finite")
        if not math.isfinite(self.promotion_min_delta):
            raise ValueError("promotion_min_delta must be finite")
        return self

    def merged(self, **overrides: Any) -> TaskConfig:
        data = self.model_dump()
        params = {**data.pop("params", {})}
        for k, v in overrides.items():
            if k in data:
                data[k] = v
            else:
                params[k] = v
        return TaskConfig(**data, params=params)


@dataclass
class Dataset:
    """A prepared training frame plus its feature spec."""

    frame: pd.DataFrame
    spec: FeatureSpec
    kind: str = "tabular"  # tabular | timeseries | text | vision | interactions

    def __len__(self) -> int:
        return len(self.frame)

    def resolve_time_col(self, time_col: str | None = None) -> str | None:
        """Pick an explicit or inferred date column for chronological splits."""
        if time_col and time_col in self.frame.columns:
            return time_col
        if self.spec.date_col and self.spec.date_col in self.frame.columns:
            return self.spec.date_col
        for candidate in _TIME_COL_CANDIDATES:
            if candidate in self.frame.columns:
                return candidate
        return None

    def split(
        self,
        val: float = 0.2,
        test: float = 0.1,
        seed: int = 42,
        *,
        time_col: str | None = None,
        strategy: str | None = None,
    ) -> tuple[pd.DataFrame, pd.DataFrame, pd.DataFrame]:
        """Partition into train / val / test.

        ``strategy``:
        - ``"random"`` — shuffle then cut (default for non-temporal frames)
        - ``"time"`` — sort by ``time_col`` (or inferred date) ascending; hold out
          the latest rows for val/test
        - ``None`` — use time split when a date/as_of column is available or
          ``kind`` is ``timeseries`` / ``temporal``; otherwise random
        """
        resolved = self.resolve_time_col(time_col)
        use_time = strategy == "time" or (
            strategy is None and (resolved is not None or self.kind in ("timeseries", "temporal"))
        )
        if use_time and resolved is not None:
            df = self.frame.sort_values(resolved, kind="stable").reset_index(drop=True)
            n = len(df)
            n_test = int(n * test)
            n_val = int(n * val)
            # Earliest → train, middle → val, latest → test.
            train_df = df.iloc[: max(0, n - n_test - n_val)]
            val_df = df.iloc[max(0, n - n_test - n_val) : max(0, n - n_test)]
            test_df = df.iloc[max(0, n - n_test) :]
            return train_df, val_df, test_df
        if use_time and resolved is None and self.spec.id_cols:
            # No date column: chronological-by-id is still better than shuffle
            # for entity tables that were loaded in insertion order.
            sort_cols = [c for c in self.spec.id_cols if c in self.frame.columns]
            df = (
                self.frame.sort_values(sort_cols, kind="stable").reset_index(drop=True)
                if sort_cols
                else self.frame.reset_index(drop=True)
            )
            n = len(df)
            n_test = int(n * test)
            n_val = int(n * val)
            train_df = df.iloc[: max(0, n - n_test - n_val)]
            val_df = df.iloc[max(0, n - n_test - n_val) : max(0, n - n_test)]
            test_df = df.iloc[max(0, n - n_test) :]
            return train_df, val_df, test_df

        df = self.frame.sample(frac=1.0, random_state=seed).reset_index(drop=True)
        n = len(df)
        n_test = int(n * test)
        n_val = int(n * val)
        test_df = df.iloc[:n_test]
        val_df = df.iloc[n_test : n_test + n_val]
        train_df = df.iloc[n_test + n_val :]
        return train_df, val_df, test_df


@dataclass
class TrainResult:
    task: str
    metrics: dict[str, float]
    run_id: str | None = None
    model_uri: str | None = None
    model_version: str | None = None
    params: dict[str, Any] = field(default_factory=dict)
    n_rows: int = 0
    promoted: bool = False
    promotion: dict[str, Any] = field(default_factory=dict)


@dataclass
class Predictions:
    """Prediction output: id columns + prediction columns."""

    frame: pd.DataFrame
    task: str
    value_col: str = "prediction"
    score_col: str | None = None

    def records(self) -> list[dict[str, Any]]:
        return self.frame.to_dict(orient="records")

    def head(self, n: int = 5) -> pd.DataFrame:
        return self.frame.head(n)
