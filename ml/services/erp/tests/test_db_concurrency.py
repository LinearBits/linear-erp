from __future__ import annotations

import threading
from typing import Any
from unittest.mock import MagicMock

import linearml_erp.core.db as db_mod


def test_get_engine_dispose_and_clear_are_thread_safe(monkeypatch: Any) -> None:
    created: list[MagicMock] = []
    created_lock = threading.Lock()
    barrier = threading.Barrier(8)
    errors: list[BaseException] = []

    def fake_create_engine(*args: Any, **kwargs: Any) -> MagicMock:
        eng = MagicMock(name=f"engine-{len(created)}")
        with created_lock:
            created.append(eng)
        return eng

    monkeypatch.setattr(db_mod, "create_engine", fake_create_engine)
    db_mod.get_engine.cache_clear()
    try:

        def worker(i: int) -> None:
            try:
                barrier.wait()
                for _ in range(25):
                    _ = db_mod.get_engine()
                    if i % 3 == 0:
                        db_mod.dispose_engine()
                    elif i % 3 == 1:
                        db_mod.get_engine.cache_clear()
            except BaseException as exc:  # pragma: no cover - asserted empty
                errors.append(exc)

        threads = [threading.Thread(target=worker, args=(i,)) for i in range(8)]
        for t in threads:
            t.start()
        for t in threads:
            t.join()

        assert errors == []
        assert created
        assert all(eng.dispose.call_count <= 1 for eng in created)
    finally:
        db_mod.dispose_engine()
        db_mod.get_engine.cache_clear()
