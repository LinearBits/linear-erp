"""Feature layer: declarative specs, reusable transforms, synthetic generators."""

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.features.synthetic import (
    synthesize,
    synthesize_interactions,
    synthesize_timeseries,
)
from linearml_erp.core.features.transforms import (
    add_calendar_features,
    calendar_feature_matrix,
    coerce_categorical,
    coerce_numeric,
    make_supervised_windows,
    make_supervised_windows_multi,
    rfm,
)

__all__ = [
    "FeatureSpec",
    "add_calendar_features",
    "calendar_feature_matrix",
    "coerce_categorical",
    "coerce_numeric",
    "make_supervised_windows",
    "make_supervised_windows_multi",
    "rfm",
    "synthesize",
    "synthesize_interactions",
    "synthesize_timeseries",
]
