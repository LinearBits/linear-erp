"""Time-series forecasting model archetype (LSTM + classical direct/seasonal)."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any, ClassVar

import numpy as np
import pandas as pd

from linearml_erp.core import evaluation
from linearml_erp.core.archetypes.common import _estimator_params, _load_keras, _save_keras
from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.data_access import load_timeseries_or_synthesize
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx


class _SeasonalNaiveForecaster:
    def __init__(self, *, horizon: int, period: int) -> None:
        self.horizon = horizon
        self.period = period
        self._linearml_engine = "classical-forecast-seasonal"
        self._linearml_model_spec = {
            "name": "forecast.seasonal_naive",
            "problem_type": "forecasting",
            "family": "seasonal-naive",
            "license_spdx": "bsd-3-clause",
            "cost_tier": "tiny",
        }

    def fit(self, values: np.ndarray, targets: np.ndarray) -> _SeasonalNaiveForecaster:
        return self

    def predict(self, values: np.ndarray, verbose: int = 0) -> np.ndarray:
        del verbose
        history = np.asarray(values)[:, :, 0]
        period = max(1, min(self.period, history.shape[1]))
        pattern = history[:, -period:]
        return pattern[:, np.arange(self.horizon) % period]


class TimeSeriesForecastTask(BaseTask):
    id_col: ClassVar[str] = "series_id"
    date_col: ClassVar[str] = "ds"
    value_col: ClassVar[str] = "y"
    lookback: ClassVar[int] = 28
    horizon: ClassVar[int] = 7
    sql: ClassVar[str] = ""
    n_series: ClassVar[int] = 40
    length: ClassVar[int] = 200
    # Demand/revenue are non-negative; cashflow net can be negative — opt out there.
    clip_nonnegative: ClassVar[bool] = True
    # Append dow sin/cos as extra LSTM input channels (value stays channel 0).
    use_calendar_features: ClassVar[bool] = True
    # ERP forecast inputs represent daily totals; missing days are zero-activity days.
    frequency: ClassVar[str] = "D"
    fill_missing_periods: ClassVar[bool] = True

    @property
    def n_features(self) -> int:
        return 3 if self.use_calendar_features else 1

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        from linearml_erp.core.features.transforms import add_calendar_features

        frame = load_timeseries_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            id_col=self.id_col,
            date_col=self.date_col,
            value_col=self.value_col,
            n_series=self.n_series,
            length=self.length,
        )
        if self.fill_missing_periods:
            frame = self._regularize_frame(frame)
        if self.use_calendar_features and self.date_col in frame.columns:
            frame = add_calendar_features(frame, self.date_col)
        numeric = [self.value_col]
        if self.use_calendar_features:
            numeric = [self.value_col, "dow_sin", "dow_cos"]
        spec = FeatureSpec(id_cols=[self.id_col], numeric=numeric)
        return Dataset(frame=frame, spec=spec, kind="timeseries")

    def _regularize_frame(self, frame: pd.DataFrame) -> pd.DataFrame:
        if frame.empty:
            return frame
        work = frame[[self.id_col, self.date_col, self.value_col]].copy()
        work[self.date_col] = pd.to_datetime(work[self.date_col], errors="coerce")
        work[self.value_col] = pd.to_numeric(work[self.value_col], errors="coerce").fillna(0.0)
        work = work.dropna(subset=[self.id_col, self.date_col])
        groups: list[pd.DataFrame] = []
        for series_id, group in work.groupby(self.id_col, sort=False):
            daily = group.groupby(self.date_col, sort=True)[self.value_col].sum()
            index = pd.date_range(daily.index.min(), daily.index.max(), freq=self.frequency)
            regular = daily.reindex(index, fill_value=0.0).rename_axis(self.date_col).reset_index()
            regular[self.id_col] = series_id
            groups.append(regular[[self.id_col, self.date_col, self.value_col]])
        return pd.concat(groups, ignore_index=True) if groups else work.iloc[0:0]

    def _series_window_counts(
        self, lengths: list[int], val_fraction: float
    ) -> list[tuple[int, int, int, int]]:
        """Per series: windows, train windows, validation start, train end."""
        out: list[tuple[int, int, int, int]] = []
        for n in lengths:
            n_windows = n - self.lookback - self.horizon + 1
            if n_windows <= 0:
                out.append((0, 0, 0, 0))
                continue
            if val_fraction <= 0 or n_windows == 1:
                n_val = 0
            else:
                n_val = max(1, int(n_windows * val_fraction))
                n_val = min(n_val, n_windows - 1)
            val_start = n_windows - n_val
            n_train = val_start if n_val == 0 else max(0, val_start - self.horizon + 1)
            if n_train == 0:
                n_val = 0
                val_start = n_windows
                n_train = n_windows
            # Points used by training windows (inputs + targets).
            train_end = n_train + self.lookback + self.horizon - 1
            out.append((n_windows, n_train, val_start, train_end))
        return out

    def _feature_matrix(self, group: pd.DataFrame, mean: float, std: float) -> np.ndarray:
        """Build (T, n_features) with scaled y in channel 0 (+ optional calendar)."""
        from linearml_erp.core.features.transforms import calendar_feature_matrix

        raw = (
            pd.to_numeric(group[self.value_col], errors="coerce")
            .fillna(0.0)
            .to_numpy(dtype="float32")
        )
        scaled = ((raw - mean) / std).astype("float32")[:, None]
        if not self.use_calendar_features:
            return scaled
        cal = calendar_feature_matrix(group[self.date_col])
        return np.concatenate([scaled, cal], axis=1)

    def _windows(
        self, ds: Dataset, val_fraction: float = 0.0
    ) -> tuple[np.ndarray, np.ndarray, np.ndarray, np.ndarray, float, float]:
        """Build supervised windows with train-only scale and per-series time holdout.

        Scale (mean/std) is fit only on the training portion of each series
        (pooled). Validation windows are the last windows of each series, not
        the last rows of the concatenated array. When calendar features are on,
        X is multivariate ``(lookback, 1 + calendar_channels)``.
        """
        from linearml_erp.core.features.transforms import make_supervised_windows_multi

        frame = ds.frame.sort_values([self.id_col, self.date_col])
        groups: list[pd.DataFrame] = [g for _, g in frame.groupby(self.id_col, sort=False)]
        raw_groups = [
            pd.to_numeric(g[self.value_col], errors="coerce").fillna(0.0).to_numpy(dtype="float32")
            for g in groups
        ]

        counts = self._series_window_counts([len(s) for s in raw_groups], val_fraction)
        train_parts = [
            s[:train_end]
            for s, (_, n_train, _, train_end) in zip(raw_groups, counts, strict=True)
            if n_train > 0
        ]
        if train_parts:
            train_vals = np.concatenate(train_parts)
            mean, std = float(train_vals.mean()), float(train_vals.std() or 1.0)
        else:
            mean, std = 0.0, 1.0

        xs_tr, ys_tr, xs_va, ys_va = [], [], [], []
        n_feat = self.n_features
        for group, raw, (n_windows, n_train, val_start, _) in zip(
            groups, raw_groups, counts, strict=True
        ):
            if n_windows <= 0:
                continue
            feats = self._feature_matrix(group, mean, std)
            target = (raw - mean) / std
            wx, wy = make_supervised_windows_multi(feats, target, self.lookback, self.horizon)
            if n_train > 0:
                xs_tr.append(wx[:n_train])
                ys_tr.append(wy[:n_train])
            if val_start < n_windows:
                xs_va.append(wx[val_start:])
                ys_va.append(wy[val_start:])

        empty_x = np.empty((0, self.lookback, n_feat), dtype="float32")
        empty_y = np.empty((0, self.horizon), dtype="float32")
        x_tr = np.concatenate(xs_tr) if xs_tr else empty_x
        y_tr = np.concatenate(ys_tr) if ys_tr else empty_y
        x_va = np.concatenate(xs_va) if xs_va else empty_x.copy()
        y_va = np.concatenate(ys_va) if ys_va else empty_y.copy()
        return x_tr, y_tr, x_va, y_va, mean, std

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        if cfg.estimator:
            aliases = {
                "forecast.seasonal_naive": None,
                "forecast.ridge_direct": "regression.ridge",
                "forecast.hist_gradient_boosting_direct": ("regression.hist_gradient_boosting"),
                "regression.ridge": "regression.ridge",
                "regression.hist_gradient_boosting": "regression.hist_gradient_boosting",
            }
            if cfg.estimator not in aliases:
                choices = ", ".join(sorted(aliases))
                raise ValueError(
                    f"unsupported CPU forecast estimator {cfg.estimator!r}; choices: {choices}"
                )
            seasonal_period = int(cfg.params.get("seasonal_period", 7))
            if seasonal_period < 1:
                raise ValueError("seasonal_period must be positive")
            variation_name = aliases[cfg.estimator]
            if variation_name is None:
                return _SeasonalNaiveForecaster(horizon=self.horizon, period=seasonal_period)

            from linearml_core.model_zoo import default_model_zoo
            from sklearn.multioutput import MultiOutputRegressor
            from sklearn.pipeline import make_pipeline
            from sklearn.preprocessing import StandardScaler

            variation = default_model_zoo(seed=cfg.seed, cpu_threads=cfg.cpu_threads).get(
                variation_name
            )
            base = variation.build(**_estimator_params(cfg))
            estimator = MultiOutputRegressor(base, n_jobs=cfg.cpu_threads)
            model = make_pipeline(StandardScaler(), estimator)
            model._linearml_engine = "classical-forecast-direct"  # type: ignore[attr-defined]
            model._linearml_model_spec = {  # type: ignore[attr-defined]
                **variation.metadata(),
                "name": cfg.estimator,
                "base_model": variation.name,
                "problem_type": "forecasting",
                "strategy": "direct-multi-output",
            }
            return model
        from linearml_erp.core.models import build_lstm_forecaster

        return build_lstm_forecaster(
            self.lookback,
            self.horizon,
            n_features=self.n_features,
            learning_rate=cfg.learning_rate,
        )

    def _forecast_predict(self, model: Any, values: np.ndarray) -> np.ndarray:
        engine = getattr(model, "_linearml_engine", None)
        if engine == "classical-forecast-direct":
            return np.asarray(model.predict(values.reshape(len(values), -1)), dtype=float)
        return np.asarray(model.predict(values, verbose=0), dtype=float)

    def _seasonal_baseline(self, values: np.ndarray, period: int = 7) -> np.ndarray:
        return _SeasonalNaiveForecaster(horizon=self.horizon, period=period).predict(values)

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        x_tr, y_tr, x_va, y_va, mean, std = self._windows(ds, val_fraction=cfg.val_split)
        self._scale = (mean, std)
        if len(x_tr) == 0:
            return model, {"mae": float("nan"), "smape": float("nan")}
        engine = getattr(model, "_linearml_engine", None)
        if engine == "classical-forecast-direct":
            model.fit(x_tr.reshape(len(x_tr), -1), y_tr)
        elif engine == "classical-forecast-seasonal":
            model.fit(x_tr, y_tr)
        else:
            val_data = (x_va, y_va) if len(x_va) else None
            model.fit(
                x_tr,
                y_tr,
                validation_data=val_data,
                epochs=cfg.epochs,
                batch_size=cfg.batch_size,
                verbose=0,
            )
        eval_x, eval_y = (x_va, y_va) if len(x_va) else (x_tr, y_tr)
        pred = self._forecast_predict(model, eval_x) * std + mean
        true = eval_y * std + mean
        if self.clip_nonnegative:
            pred = np.clip(pred, 0, None)
        metrics = evaluation.forecast_metrics(true, pred)
        seasonal_period = int(cfg.params.get("seasonal_period", 7))
        naive = self._seasonal_baseline(eval_x, seasonal_period) * std + mean
        if self.clip_nonnegative:
            naive = np.clip(naive, 0, None)
        baseline = evaluation.forecast_metrics(true, naive)
        metrics.update(
            {
                "baseline_mae": baseline["mae"],
                "baseline_smape": baseline["smape"],
                "beats_baseline": float(metrics["mae"] < baseline["mae"]),
                "training_windows": float(len(x_tr)),
                "evaluation_validation_windows": float(len(x_va)),
                "engine_classical": float(
                    engine
                    in {
                        "classical-forecast-direct",
                        "classical-forecast-seasonal",
                    }
                ),
            }
        )
        return model, metrics

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        mean, std = getattr(self, "_scale", (0.0, 1.0))
        columns = [self.id_col, "prediction", "forecast", "forecast_start"]
        if ds.frame.empty:
            return Predictions(pd.DataFrame(columns=columns), self.name, value_col="prediction")

        frame = ds.frame.sort_values([self.id_col, self.date_col])
        offset = pd.tseries.frequencies.to_offset(self.frequency)
        windows: list[np.ndarray] = []
        series_meta: list[tuple[Any, str | None]] = []
        for sid, g in frame.groupby(self.id_col):
            if len(g) < self.lookback:
                continue
            tail = g.iloc[-self.lookback :]
            windows.append(self._feature_matrix(tail, mean, std))
            # The forecast's first step is the period after the series' last one.
            last = pd.to_datetime(tail[self.date_col], errors="coerce").max()
            if pd.isna(last):
                last = pd.to_datetime(g[self.date_col], errors="coerce").max()
            start = last + offset
            series_meta.append((sid, None if pd.isna(start) else start.date().isoformat()))

        if not windows:
            return Predictions(pd.DataFrame(columns=columns), self.name, value_col="prediction")

        batch = np.stack(windows, axis=0)
        raw_preds = np.asarray(self._forecast_predict(model, batch), dtype=float)
        if raw_preds.ndim == 1:
            raw_preds = (
                raw_preds[None, :] if len(windows) == 1 else raw_preds[:, None]
            )
        elif raw_preds.shape[0] == 1 and len(windows) > 1:
            raw_preds = np.broadcast_to(raw_preds, (len(windows), raw_preds.shape[1]))

        forecasts = raw_preds * std + mean
        if self.clip_nonnegative:
            forecasts = np.clip(forecasts, 0, None)

        rows = []
        for (sid, forecast_start), fc in zip(series_meta, forecasts, strict=True):
            fc_1d = np.asarray(fc, dtype=float).ravel()
            rows.append(
                {
                    self.id_col: sid,
                    "prediction": float(fc_1d.sum()),
                    "forecast": json.dumps([round(float(v), 3) for v in fc_1d]),
                    "forecast_start": forecast_start,
                }
            )
        out = pd.DataFrame(rows, columns=columns)
        return Predictions(out, self.name, value_col="prediction")

    def save_model(self, model: Any, path: Path) -> None:
        engine = getattr(model, "_linearml_engine", None)
        if engine in {"classical-forecast-direct", "classical-forecast-seasonal"}:
            import joblib

            joblib.dump(model, path / "model.joblib")
            (path / "model-engine.json").write_text(
                json.dumps(
                    {
                        "engine": engine,
                        "model_spec": getattr(model, "_linearml_model_spec", {}),
                    },
                    indent=2,
                ),
                encoding="utf-8",
            )
        else:
            _save_keras(model, path)
        mean, std = getattr(self, "_scale", (0.0, 1.0))
        (path / "scale.json").write_text(json.dumps({"mean": mean, "std": std}), encoding="utf-8")

    def load_model(self, path: Path) -> Any:
        if (path / "model.joblib").is_file():
            import joblib

            model = joblib.load(path / "model.joblib")
            metadata_path = path / "model-engine.json"
            if metadata_path.is_file():
                metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
                model._linearml_engine = metadata["engine"]  # type: ignore[attr-defined]
                model._linearml_model_spec = metadata.get("model_spec", {})  # type: ignore[attr-defined]
        else:
            model = _load_keras(path)
        meta = path / "scale.json"
        if meta.exists():
            d = json.loads(meta.read_text(encoding="utf-8"))
            self._scale = (d["mean"], d["std"])
        return model
