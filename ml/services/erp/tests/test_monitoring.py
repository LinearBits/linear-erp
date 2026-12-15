"""Drift monitoring: numpy fallback detects population shift."""

from __future__ import annotations

from pathlib import Path

import numpy as np
import pandas as pd

from linearml_erp.core import monitoring


def test_numeric_drift_detects_shift() -> None:
    rng = np.random.default_rng(0)
    reference = pd.DataFrame({"x": rng.normal(0, 1, 500), "y": rng.normal(0, 1, 500)})
    current = pd.DataFrame({"x": rng.normal(6, 1, 500), "y": rng.normal(0, 1, 500)})
    out = monitoring._numeric_drift(reference, current)
    assert out["n_drifted"] >= 1
    assert out["z_scores"]["x"] > out["z_scores"]["y"]


def test_numeric_drift_stable_when_similar() -> None:
    rng = np.random.default_rng(1)
    reference = pd.DataFrame({"x": rng.normal(0, 1, 500)})
    current = pd.DataFrame({"x": rng.normal(0, 1, 500)})
    out = monitoring._numeric_drift(reference, current)
    assert out["n_drifted"] == 0


def test_drift_report_returns_summary(tmp_path: Path) -> None:
    reference = pd.DataFrame({"x": range(100)})
    current = pd.DataFrame({"x": range(50, 150)})
    summary = monitoring.drift_report(reference, current, tmp_path / "report.html")
    assert "n_drifted" in summary


def test_prediction_mean_drift_flags_shift(tmp_path: Path) -> None:
    from types import SimpleNamespace

    baseline_preds = SimpleNamespace(
        frame=pd.DataFrame({"score": [0.1, 0.2, 0.15]}),
        score_col="score",
        value_col="prediction",
    )
    monitoring.write_score_baseline(tmp_path, baseline_preds)
    drifted = SimpleNamespace(
        frame=pd.DataFrame({"score": [0.8, 0.9, 0.85]}),
        score_col="score",
        value_col="prediction",
    )
    out = monitoring.prediction_mean_drift(drifted, tmp_path)
    assert out["prediction_mean_drifted"] is True
    assert out["prediction_mean_abs_delta"] > monitoring.PREDICTION_MEAN_ABS_THRESHOLD


def test_unbounded_predictions_drift_on_their_own_scale(tmp_path: Path) -> None:
    from types import SimpleNamespace

    def preds(values: list[float]) -> SimpleNamespace:
        return SimpleNamespace(
            frame=pd.DataFrame({"prediction": values}), score_col=None, value_col="prediction"
        )

    monitoring.write_score_baseline(tmp_path, preds([100.0, 120.0, 140.0, 160.0]))
    small = monitoring.prediction_mean_drift(preds([101.0, 121.0, 141.0, 161.0]), tmp_path)
    assert small["prediction_mean_drifted"] is False  # 1 unit on a spread of ~22
    large = monitoring.prediction_mean_drift(preds([150.0, 170.0, 190.0, 210.0]), tmp_path)
    assert large["prediction_mean_drifted"] is True


def test_baseline_sample_is_drawn_from_the_whole_frame() -> None:
    from types import SimpleNamespace

    frame = pd.DataFrame({"series_id": [f"s{i // 10}" for i in range(2000)], "y": range(2000)})
    tabular = monitoring.baseline_sample(SimpleNamespace(frame=frame, kind="tabular"), rows=100)
    assert len(tabular) == 100 and tabular["y"].max() > 500
    spec = SimpleNamespace(id_cols=["series_id"])
    series = monitoring.baseline_sample(
        SimpleNamespace(frame=frame, kind="timeseries", spec=spec), rows=100
    )
    counts = series.groupby("series_id").size()
    assert len(counts) == 10 and (counts == 10).all()  # whole series only
