"""Time-series windowing: train-only scale + per-series temporal val holdout."""

from __future__ import annotations

import numpy as np
import pandas as pd

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset
from linearml_erp.core.task_types import TimeSeriesForecastTask
from linearml_erp.tasks.forecasting.cashflow_forecast import CashflowForecast
from linearml_erp.tasks.forecasting.demand_forecast import DemandForecast


class _TinyForecast(TimeSeriesForecastTask):
    lookback = 4
    horizon = 2


def _frame(n_series: int = 2, length: int = 20) -> Dataset:
    rows = []
    for s in range(n_series):
        for t in range(length):
            rows.append(
                {
                    "series_id": f"s{s}",
                    "ds": pd.Timestamp("2024-01-01") + pd.Timedelta(days=t),
                    "y": float(10 * s + t),
                }
            )
    return Dataset(
        frame=pd.DataFrame(rows),
        spec=FeatureSpec(id_cols=["series_id"], numeric=["y"]),
        kind="timeseries",
    )


def test_windows_scale_uses_train_portion_only() -> None:
    task = _TinyForecast()
    ds = _frame(n_series=1, length=20)
    # Purging overlapping targets leaves 11 train windows and train_end=16.
    idx = ds.frame.index[ds.frame.groupby("series_id").cumcount() >= 16]
    ds.frame.loc[idx, "y"] = 1_000.0
    _, _, _, _, mean, std = task._windows(ds, val_fraction=0.25)
    train_vals = np.arange(16, dtype="float32")  # series-0 ramp before spike
    assert abs(mean - float(train_vals.mean())) < 1e-3
    assert abs(std - float(train_vals.std())) < 1e-3
    # Global scale over the full series would be pulled toward 1000.
    global_mean = float(ds.frame["y"].mean())
    assert global_mean > mean + 50


def test_windows_val_is_per_series_tail() -> None:
    task = _TinyForecast()
    ds = _frame(n_series=3, length=24)
    x_tr, y_tr, x_va, y_va, _, _ = task._windows(ds, val_fraction=0.2)
    # Each series: 19 windows, 3 validation, and 1 purged boundary window.
    assert len(x_tr) == 15 * 3
    assert len(x_va) == 3 * 3
    assert y_tr.shape[1] == task.horizon
    assert y_va.shape[1] == task.horizon
    # Calendar channels: [y_scaled, dow_sin, dow_cos]
    assert x_tr.shape[2] == task.n_features == 3


def test_window_targets_do_not_overlap_across_split() -> None:
    task = _TinyForecast()
    n_windows, n_train, val_start, _ = task._series_window_counts([24], 0.2)[0]
    train_target_points = {
        point
        for start in range(n_train)
        for point in range(start + task.lookback, start + task.lookback + task.horizon)
    }
    val_target_points = {
        point
        for start in range(val_start, n_windows)
        for point in range(start + task.lookback, start + task.lookback + task.horizon)
    }
    assert train_target_points.isdisjoint(val_target_points)


def test_regularize_frame_fills_missing_daily_periods() -> None:
    task = _TinyForecast()
    frame = pd.DataFrame(
        {
            "series_id": ["a", "a"],
            "ds": [pd.Timestamp("2024-01-01"), pd.Timestamp("2024-01-03")],
            "y": [2.0, 5.0],
        }
    )
    regular = task._regularize_frame(frame)
    assert regular["y"].tolist() == [2.0, 0.0, 5.0]


def test_ndcg_at_k_ranks_relevant_first() -> None:
    from linearml_erp.core.evaluation import ndcg_at_k

    y_true = [1, 0, 1, 0]
    y_score = [0.9, 0.1, 0.8, 0.2]
    groups = ["a", "a", "b", "b"]
    assert ndcg_at_k(y_true, y_score, groups, k=2) == 1.0


def test_cashflow_disables_nonnegative_clip() -> None:
    assert DemandForecast.clip_nonnegative is True
    assert CashflowForecast.clip_nonnegative is False


def test_demand_sql_uses_net_signed_quantity() -> None:
    sql = DemandForecast.sql.lower()
    assert "sum(-sm.quantity)" in sql.replace(" ", "")
    assert "sum(abs(" not in sql.replace(" ", "")


def test_predict_respects_clip_flag() -> None:
    class _NegForecast(TimeSeriesForecastTask):
        lookback = 3
        horizon = 2
        clip_nonnegative = False

    class _ClipForecast(TimeSeriesForecastTask):
        lookback = 3
        horizon = 2
        clip_nonnegative = True

    class _Model:
        def predict(self, window, verbose=0):
            return np.array([[-1.0, -2.0]])

    ds = Dataset(
        frame=pd.DataFrame(
            {
                "series_id": ["a"] * 5,
                "ds": pd.date_range("2024-01-01", periods=5),
                "y": [1.0, 2.0, 3.0, 4.0, 5.0],
            }
        ),
        spec=FeatureSpec(id_cols=["series_id"], numeric=["y"]),
        kind="timeseries",
    )
    neg = _NegForecast()
    neg._scale = (0.0, 1.0)
    clip = _ClipForecast()
    clip._scale = (0.0, 1.0)
    assert neg.predict(_Model(), ds).frame["prediction"].iloc[0] == -3.0
    clipped = clip.predict(_Model(), ds).frame.iloc[0]
    assert clipped["prediction"] == 0.0
    assert clipped["forecast"] == "[0.0, 0.0]"


def test_predict_dates_the_forecast_from_each_series_end() -> None:
    class _Model:
        def predict(self, window, verbose=0):
            return np.array([[1.0, 2.0]])

    task = _TinyForecast()
    task._scale = (0.0, 1.0)
    ds = _frame(n_series=2, length=6)
    ds.frame.loc[ds.frame["series_id"] == "s1", "ds"] -= pd.Timedelta(days=3)
    out = task.predict(_Model(), Dataset(ds.frame, ds.spec, kind="timeseries")).frame
    starts = dict(zip(out["series_id"], out["forecast_start"], strict=True))
    assert starts == {"s0": "2024-01-07", "s1": "2024-01-04"}


def test_forecast_sql_leaves_out_the_partial_day() -> None:
    from linearml_erp.tasks.forecasting.revenue_forecast import RevenueForecast
    from linearml_erp.tasks.forecasting.staffing_forecast import StaffingForecast

    for task in (DemandForecast, RevenueForecast, StaffingForecast, CashflowForecast):
        assert "< date_trunc('day', now())" in task.sql, task.name
