"""Metric helpers."""

from __future__ import annotations

import numpy as np

from linearml_erp.core import evaluation


def test_regression_metrics_perfect() -> None:
    y = np.array([1.0, 2.0, 3.0, 4.0])
    m = evaluation.regression_metrics(y, y)
    assert m["mae"] == 0
    assert m["rmse"] == 0
    assert m["r2"] == 1.0


def test_classification_auc_separable() -> None:
    y_true = np.array([0, 0, 1, 1])
    y_prob = np.array([0.1, 0.2, 0.8, 0.9])
    m = evaluation.classification_metrics(y_true, y_prob)
    assert m["auc"] == 1.0
    assert m["accuracy"] == 1.0


def test_classification_auc_counts_ties_as_half() -> None:
    constant = np.array([0.5, 0.5, 0.5, 0.5])
    assert evaluation.classification_metrics(np.array([1, 0, 1, 0]), constant)["auc"] == 0.5
    assert evaluation.classification_metrics(np.array([0, 1, 0, 1]), constant)["auc"] == 0.5
    y_true = np.array([0, 1, 0, 1, 1, 0])
    y_prob = np.array([0.2, 0.4, 0.4, 0.9, 0.2, 0.1])
    # pairs (pos, neg): 0.4>0.2, 0.4=0.4, 0.4>0.1, 0.9>all, 0.2=0.2, 0.2<0.4, 0.2>0.1
    assert abs(evaluation.classification_metrics(y_true, y_prob)["auc"] - 7 / 9) < 1e-12


def test_forecast_metrics_keys() -> None:
    y = np.array([10.0, 20.0, 30.0])
    p = np.array([11.0, 19.0, 33.0])
    m = evaluation.forecast_metrics(y, p)
    assert {"mae", "rmse", "mape", "smape", "r2"} <= set(m)


def test_multiclass_accuracy() -> None:
    m = evaluation.accuracy_multiclass(np.array([0, 1, 2]), np.array([0, 1, 1]))
    assert abs(m["accuracy"] - 2 / 3) < 1e-9
