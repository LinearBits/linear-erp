"""Model archetype implementations re-exported via ``linearml_erp.core.task_types``."""

from __future__ import annotations

from linearml_erp.core.archetypes.anomaly import AnomalyTask
from linearml_erp.core.archetypes.clustering import ClusteringTask, _InductiveAgglomerative
from linearml_erp.core.archetypes.forecast import TimeSeriesForecastTask, _SeasonalNaiveForecaster
from linearml_erp.core.archetypes.retrieval import RetrievalTask
from linearml_erp.core.archetypes.tabular import RankingTask, TabularSupervisedTask
from linearml_erp.core.archetypes.text import TextClassifierTask, TextEmbeddingTask
from linearml_erp.core.archetypes.vision import VisionClassifierTask

__all__ = [
    "AnomalyTask",
    "ClusteringTask",
    "RankingTask",
    "RetrievalTask",
    "TabularSupervisedTask",
    "TextClassifierTask",
    "TextEmbeddingTask",
    "TimeSeriesForecastTask",
    "VisionClassifierTask",
    "_InductiveAgglomerative",
    "_SeasonalNaiveForecaster",
]
