from __future__ import annotations

import sys
from types import SimpleNamespace

import pytest

from linearml_erp.core import tracking


class FakeRunContext:
    def __init__(self) -> None:
        self.exit_args: tuple[object, object, object] | None = None

    def __enter__(self):
        return SimpleNamespace(info=SimpleNamespace(run_id="run-1"))

    def __exit__(self, exception_type, exception, traceback) -> bool:
        self.exit_args = (exception_type, exception, traceback)
        return False


def test_failed_run_is_reported_to_mlflow(monkeypatch: pytest.MonkeyPatch) -> None:
    context = FakeRunContext()
    monkeypatch.setitem(sys.modules, "mlflow", SimpleNamespace(start_run=lambda **_: context))
    monkeypatch.setattr(tracking, "init_mlflow", lambda: None)

    with (
        pytest.raises(ValueError, match="bad data"),
        tracking.start_run("customer.churn"),
    ):
        raise ValueError("bad data")

    assert context.exit_args is not None
    exception_type, exception, traceback = context.exit_args
    assert exception_type is ValueError
    assert str(exception) == "bad data"
    assert traceback is not None
