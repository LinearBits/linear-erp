"""Task-type base classes (model archetypes).

Each archetype implements the ``BaseTask`` modelling hooks generically for a
family of models. Concrete tasks subclass one of these and only implement
``prepare_data`` (their SQL + feature spec). Supported archetypes:

- ``TabularSupervisedTask``   classification / regression (DNN feature columns)
- ``RankingTask``             pointwise binary ranking with grouped NDCG@k
- ``AnomalyTask``             autoencoder reconstruction-error detection
- ``TimeSeriesForecastTask``  LSTM / classical sequence forecasting
- ``TextClassifierTask``      text classification
- ``TextEmbeddingTask``       text -> embedding vectors (for pgvector search)
- ``ClusteringTask``          autoencoder + KMeans segmentation
- ``RetrievalTask``           TFRS two-tower (popularity fallback)
- ``VisionClassifierTask``    MobileNetV2 transfer learning
"""

from __future__ import annotations

from linearml_erp.core.archetypes.anomaly import AnomalyTask
from linearml_erp.core.archetypes.clustering import ClusteringTask, _InductiveAgglomerative
from linearml_erp.core.archetypes.common import (
    _estimator_params,
    _ids_frame,
    _load_keras,
    _save_keras,
    _unsupervised_split,
)
from linearml_erp.core.archetypes.forecast import (
    TimeSeriesForecastTask,
    _SeasonalNaiveForecaster,
)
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
    "_estimator_params",
    "_ids_frame",
    "_load_keras",
    "_save_keras",
    "_unsupervised_split",
]
