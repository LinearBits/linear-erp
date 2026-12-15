import asyncio
from concurrent.futures import ThreadPoolExecutor
from threading import Condition, Event
from time import monotonic, sleep
from types import SimpleNamespace

import httpx
import pytest
from fastapi.testclient import TestClient

from linearml_erp.api import create_app


@pytest.mark.parametrize(("operation", "capacity"), [("predict", 8), ("train", 1)])
def test_expensive_work_rejects_overflow_until_workers_finish(
    monkeypatch: pytest.MonkeyPatch, operation: str, capacity: int
) -> None:
    release = Event()
    started = Condition()
    count = 0

    def work(*_args, **_kwargs):
        nonlocal count
        with started:
            count += 1
            started.notify_all()
        assert release.wait(10)
        if operation == "predict":
            return []
        return SimpleNamespace(promoted=False, metrics={}, run_id="test", promotion=None)

    monkeypatch.setattr(
        "linearml_erp.core.serving.get_predictor",
        lambda: SimpleNamespace(predict_records=work),
    )
    monkeypatch.setattr(
        "linearml_erp.core.registry_tasks.get_task",
        lambda _name: SimpleNamespace(run_training=work),
    )
    body = {"records": [{}]} if operation == "predict" else {}
    with TestClient(create_app()) as client, ThreadPoolExecutor(capacity + 1) as callers:

        def request():
            return client.post(f"/{operation}/customer.churn", json=body)

        pending = [callers.submit(request) for _ in range(capacity)]
        try:
            with started:
                assert started.wait_for(lambda: count == capacity, timeout=5)
            overflow = callers.submit(request).result(timeout=2)
            assert overflow.status_code == 503
            assert overflow.headers.get("Retry-After")
            assert count == capacity
        finally:
            release.set()
        assert all(future.result(timeout=5).status_code == 200 for future in pending)
        assert request().status_code == 200


def test_timed_out_training_holds_capacity_until_worker_finishes(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    release = Event()
    started = Event()
    monkeypatch.setattr("linearml_erp.api.app.DEFAULT_TRAIN_TIMEOUT_S", 0.05)

    def train(*_args, **_kwargs):
        started.set()
        assert release.wait(10)
        return SimpleNamespace(promoted=False, metrics={}, run_id="test", promotion=None)

    monkeypatch.setattr(
        "linearml_erp.core.registry_tasks.get_task",
        lambda _name: SimpleNamespace(run_training=train),
    )
    with TestClient(create_app()) as client:
        try:
            assert client.post("/train/customer.churn", json={}).status_code == 504
            assert started.is_set()
            assert client.post("/train/customer.churn", json={}).status_code == 503
        finally:
            release.set()
        deadline = monotonic() + 2
        while True:
            response = client.post("/train/customer.churn", json={})
            if response.status_code != 503 or monotonic() >= deadline:
                break
            sleep(0.01)
        assert response.status_code == 200


def test_cancelled_request_does_not_release_running_training(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    release = Event()
    started = Event()

    def train(*_args, **_kwargs):
        started.set()
        assert release.wait(10)
        return SimpleNamespace(promoted=False, metrics={}, run_id="test", promotion=None)

    monkeypatch.setattr(
        "linearml_erp.core.registry_tasks.get_task",
        lambda _name: SimpleNamespace(run_training=train),
    )
    app = create_app()

    async def scenario():
        async with (
            app.router.lifespan_context(app),
            httpx.AsyncClient(
                transport=httpx.ASGITransport(app=app), base_url="http://test"
            ) as client,
        ):
            request = asyncio.create_task(client.post("/train/customer.churn", json={}))
            try:
                assert await asyncio.to_thread(started.wait, 5)
                request.cancel()
                with pytest.raises(asyncio.CancelledError):
                    await request
                assert (await client.post("/train/customer.churn", json={})).status_code == 503
            finally:
                release.set()

    asyncio.run(scenario())
