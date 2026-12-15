"""Dataframe validation via Pandera, derived from a :class:`FeatureSpec`.

Validation is intentionally *lenient*: numeric columns are coerced to numbers,
missing values are allowed, and failures are logged rather than raised so a
single dirty column never takes down a whole training run. Pandera is an
optional dependency (``monitoring`` extra); when it is absent this module
degrades to a light pandas-only coercion so the pipeline still runs.
"""

from __future__ import annotations

from typing import Any

import pandas as pd

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.logging import get_logger

log = get_logger(__name__)


def schema_from_spec(spec: FeatureSpec) -> Any | None:
    """Build a Pandera ``DataFrameSchema`` from a feature spec, or ``None``.

    Returns ``None`` when Pandera is not installed so callers can skip
    validation gracefully.
    """
    try:
        import pandera as pa
    except Exception:  # pragma: no cover - optional dep
        return None

    columns: dict[str, Any] = {}
    for col in spec.numeric:
        columns[col] = pa.Column(float, nullable=True, coerce=True, required=False)
    for col in spec.categorical + spec.text:
        columns[col] = pa.Column(str, nullable=True, coerce=True, required=False)
    # ``strict=False`` keeps unknown columns; ``add_missing_columns=False`` means
    # we never invent columns the model does not need.
    return pa.DataFrameSchema(columns, strict=False, coerce=True)


def validate_frame(df: pd.DataFrame, spec: FeatureSpec, *, strict: bool = False) -> pd.DataFrame:
    """Coerce/validate ``df`` against ``spec``.

    With ``strict=False`` (default) validation errors are logged and the best
    effort (coerced) frame is returned; with ``strict=True`` the underlying
    Pandera error is raised. Falls back to a pandas-only numeric coercion when
    Pandera is unavailable.
    """
    if df.empty:
        return df
    schema = schema_from_spec(spec)
    if schema is None:
        return _coerce_numeric(df, spec)
    try:
        validated: pd.DataFrame = schema.validate(df, lazy=True)
        return validated
    except Exception as exc:  # pandera.errors.SchemaErrors
        if strict:
            raise
        log.warning("validation.failed", error=str(exc).splitlines()[0][:200])
        return _coerce_numeric(df, spec)


def _coerce_numeric(df: pd.DataFrame, spec: FeatureSpec) -> pd.DataFrame:
    """Best-effort numeric coercion used when Pandera is missing or errored."""
    out = df
    numeric_present = [c for c in spec.numeric if c in df.columns]
    if numeric_present:
        out = df.copy()
        for col in numeric_present:
            out[col] = pd.to_numeric(out[col], errors="coerce")
    return out
