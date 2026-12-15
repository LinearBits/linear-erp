"""Pandera-backed dataframe validation (degrades gracefully without Pandera)."""

from __future__ import annotations

import pandas as pd

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.validation import validate_frame


def _spec() -> FeatureSpec:
    return FeatureSpec(numeric=["a", "b"], categorical=["c"], label="y")


def test_validate_coerces_numeric_strings() -> None:
    df = pd.DataFrame({"a": ["1", "2", "3"], "b": [0.5, 1.5, 2.5], "c": ["x", "y", "z"]})
    out = validate_frame(df, _spec())
    assert pd.api.types.is_numeric_dtype(out["a"])
    assert list(out["a"]) == [1.0, 2.0, 3.0]


def test_validate_keeps_extra_columns_and_missing_ok() -> None:
    # 'b' is missing (not required), and an unknown 'extra' column is preserved.
    df = pd.DataFrame({"a": [1, 2], "c": ["x", "y"], "extra": [9, 9]})
    out = validate_frame(df, _spec())
    assert "extra" in out.columns
    assert len(out) == 2


def test_validate_empty_frame_is_passthrough() -> None:
    df = pd.DataFrame({"a": []})
    out = validate_frame(df, _spec())
    assert out.empty


def test_bad_numeric_becomes_nan() -> None:
    df = pd.DataFrame({"a": ["1", "not-a-number"], "c": ["x", "y"]})
    out = validate_frame(df, _spec())
    assert pd.isna(out["a"].iloc[1])
