"""Time-series windowing: train-only scale + per-series temporal val holdout."""

from __future__ import annotations

import numpy as np
import pandas as pd
import pytest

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
                    "ds": pd.Timestamp("2024-01-01") + pd.Timedelta(t, unit="D"),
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
    ds.frame.loc[ds.frame["series_id"] == "s1", "ds"] -= pd.Timedelta(3, unit="D")
    out = task.predict(_Model(), Dataset(ds.frame, ds.spec, kind="timeseries")).frame
    starts = dict(zip(out["series_id"], out["forecast_start"], strict=True))
    assert starts == {"s0": "2024-01-07", "s1": "2024-01-04"}


def test_forecast_sql_leaves_out_the_partial_day() -> None:
    from linearml_erp.tasks.forecasting.revenue_forecast import RevenueForecast
    from linearml_erp.tasks.forecasting.staffing_forecast import StaffingForecast

    for task in (DemandForecast, RevenueForecast, StaffingForecast, CashflowForecast):
        assert "< date_trunc('day', now())" in task.sql, task.name


def test_predict_batches_all_series_in_one_call_and_slices_tail_before_featurizing() -> None:
    predict_batches: list[tuple[int, ...]] = []
    featurized_lengths: list[int] = []

    class _RecordingTask(_TinyForecast):
        def _feature_matrix(self, group: pd.DataFrame, mean: float, std: float) -> np.ndarray:
            featurized_lengths.append(len(group))
            return super()._feature_matrix(group, mean, std)

    class _BatchModel:
        def predict(self, batch: np.ndarray, verbose: int = 0) -> np.ndarray:
            del verbose
            predict_batches.append(batch.shape)
            # Distinct forecast per series from its last value in channel 0.
            last_y = batch[:, -1, 0]
            return np.stack([last_y + 1.0, last_y + 2.0], axis=1)

    task = _RecordingTask()
    task._scale = (5.0, 2.0)
    ds = _frame(n_series=4, length=50)
    # Add a too-short series (< lookback=4) that must be skipped cleanly.
    short_rows = pd.DataFrame(
        {
            "series_id": ["s_short", "s_short"],
            "ds": pd.date_range("2024-01-01", periods=2),
            "y": [1.0, 2.0],
        }
    )
    mixed = Dataset(
        frame=pd.concat([ds.frame, short_rows], ignore_index=True),
        spec=ds.spec,
        kind="timeseries",
    )

    batched_out = task.predict(_BatchModel(), mixed).frame
    assert predict_batches == [(4, task.lookback, task.n_features)]
    assert featurized_lengths == [task.lookback] * 4
    assert batched_out["series_id"].tolist() == ["s0", "s1", "s2", "s3"]

    # Verify exact numerical equivalence with single-series predictions.
    for sid in ["s0", "s1", "s2", "s3"]:
        single_ds = Dataset(
            frame=ds.frame[ds.frame["series_id"] == sid].copy(),
            spec=ds.spec,
            kind="timeseries",
        )
        single_row = task.predict(_BatchModel(), single_ds).frame.iloc[0]
        batch_row = batched_out[batched_out["series_id"] == sid].iloc[0]
        assert batch_row["prediction"] == single_row["prediction"]
        assert batch_row["forecast"] == single_row["forecast"]
        assert batch_row["forecast_start"] == single_row["forecast_start"]


def test_predict_returns_typed_empty_frame_when_no_series_meets_lookback() -> None:
    class _FailIfCalledModel:
        def predict(self, batch: np.ndarray, verbose: int = 0) -> np.ndarray:
            raise AssertionError("model.predict must not be called when no series meets lookback")

    task = _TinyForecast()
    short_ds = _frame(n_series=3, length=task.lookback - 1)
    res = task.predict(_FailIfCalledModel(), short_ds)
    assert res.frame.empty
    assert list(res.frame.columns) == ["series_id", "prediction", "forecast", "forecast_start"]


def _cash_frame(**daily: list[float | None]) -> pd.DataFrame:
    return pd.concat(
        [
            pd.DataFrame(
                {"series_id": company, "ds": pd.date_range("2024-01-01", periods=len(y)), "y": y}
            )
            for company, y in daily.items()
        ],
        ignore_index=True,
    )


def test_cashflow_leaves_out_a_company_with_an_unconverted_payment() -> None:
    frame = CashflowForecast()._regularize_frame(_cash_frame(a=[1.0, None, 3.0], b=[4.0, 5.0]))
    assert frame["series_id"].unique().tolist() == ["b"]


def test_cashflow_refuses_when_no_company_can_be_converted() -> None:
    with pytest.raises(ValueError, match="no exchange rate"):
        CashflowForecast()._regularize_frame(_cash_frame(a=[1.0, None, 3.0]))
