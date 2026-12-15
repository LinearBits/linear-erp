"""TaskConfig + Dataset behaviour."""

from __future__ import annotations

import pandas as pd

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, TaskConfig


def test_config_merged_known_and_extra() -> None:
    cfg = TaskConfig(epochs=10).merged(epochs=3, custom_param=7)
    assert cfg.epochs == 3
    assert cfg.params["custom_param"] == 7


def test_dataset_split_partitions() -> None:
    frame = pd.DataFrame({"x": range(100), "y": range(100)})
    ds = Dataset(frame=frame, spec=FeatureSpec(numeric=["x"], label="y"))
    train, val, test = ds.split(val=0.2, test=0.1, seed=0, strategy="random")
    assert len(train) + len(val) + len(test) == 100
    assert len(val) == 20
    assert len(test) == 10


def test_dataset_time_split_holds_out_latest() -> None:
    frame = pd.DataFrame(
        {
            "as_of": pd.date_range("2024-01-01", periods=100, freq="D"),
            "x": range(100),
            "y": range(100),
        }
    )
    ds = Dataset(
        frame=frame,
        spec=FeatureSpec(numeric=["x"], label="y", date_col="as_of"),
        kind="tabular",
    )
    train, val, test = ds.split(val=0.2, test=0.1, seed=0)
    assert len(train) + len(val) + len(test) == 100
    assert train["as_of"].max() <= val["as_of"].min()
    assert val["as_of"].max() <= test["as_of"].min()
    assert test["as_of"].max() == frame["as_of"].max()
