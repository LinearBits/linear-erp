"""FastAPI app builds and exposes a route per task (no TensorFlow needed)."""

from __future__ import annotations

import pytest

pytest.importorskip("fastapi")
from fastapi.testclient import TestClient

from linearml_erp.api import create_app


def test_tasks() -> None:
    client = TestClient(create_app())

    tasks = client.get("/tasks").json()
    assert len(tasks["tasks"]) == 34
    assert "forecasting" in tasks["domains"]


def test_manifest_describes_erp_service_and_is_read_only() -> None:
    client = TestClient(create_app())

    first = client.get("/manifest")
    second = client.get("/manifest")

    assert first.status_code == 200
    assert first.json() == second.json()
    assert first.json()["schema_version"] == "1.0"
    assert first.json()["service"] == "linearml-erp"
    assert first.json()["application"] == "erp"
    assert len(first.json()["capabilities"]) == 34
    assert "forecasting.demand_forecast" in first.json()["capabilities"]
    assert {"name": "train", "method": "POST", "path": "/train/{task}"} in first.json()["endpoints"]
    assert client.post("/manifest").status_code == 405
    assert client.get("/tasks").status_code == 200


def test_predict_route_registered() -> None:
    app = create_app()
    paths = {r.path for r in app.routes}
    assert "/predict/forecasting.demand_forecast" in paths
    assert "/train/customer.churn" in paths


@pytest.mark.parametrize("records", [None, [], [{"balance": 10}]])
def test_predict_records_do_not_fall_back_to_tenant_scoring(
    monkeypatch: pytest.MonkeyPatch, records: list[dict[str, int]] | None
) -> None:
    from unittest.mock import Mock

    predictor = Mock()
    predictor.predict.return_value = [{"source": "tenant"}]
    predictor.predict_records.return_value = records
    monkeypatch.setattr("linearml_erp.core.serving.get_predictor", lambda: predictor)
    client = TestClient(create_app())

    response = client.post("/predict/customer.churn", json={"records": records})

    assert response.status_code == 200
    if records is None:
        predictor.predict.assert_called_once()
        predictor.predict_records.assert_not_called()
        assert response.json()["predictions"] == [{"source": "tenant"}]
    else:
        predictor.predict.assert_not_called()
        predictor.predict_records.assert_called_once()
        assert predictor.predict_records.call_args.args[1] == records
        assert response.json()["predictions"] == records


def test_predict_requires_api_key(monkeypatch: object) -> None:
    from linearml_erp.core.config import get_settings

    monkeypatch.setattr(get_settings().api, "api_key", "s3cret")  # type: ignore[attr-defined]
    client = TestClient(create_app())

    # Missing / wrong key -> 401.
    assert client.post("/predict/customer.churn", json={}).status_code == 401
    bad = client.post("/predict/customer.churn", json={}, headers={"Authorization": "Bearer nope"})
    assert bad.status_code == 401
    # Correct key passes auth (fails later with 500: no trained model in tests).
    ok = client.post("/predict/customer.churn", json={}, headers={"Authorization": "Bearer s3cret"})
    assert ok.status_code != 401
    ok_header = client.post(
        "/predict/customer.churn",
        json={},
        headers={"X-API-Key": "s3cret"},
    )
    assert ok_header.status_code != 401


def test_predict_enforces_tenant(monkeypatch: object) -> None:
    from linearml_erp.core.config import get_settings

    monkeypatch.setattr(get_settings().api, "require_tenant", True)  # type: ignore[attr-defined]
    client = TestClient(create_app())

    # No tenant anywhere -> 400 before any model work.
    assert client.post("/predict/customer.churn", json={}).status_code == 400
    # Trusted header satisfies the tenant requirement (not a 400).
    with_hdr = client.post("/predict/customer.churn", json={}, headers={"X-Tenant-Id": "t-123"})
    assert with_hdr.status_code != 400
    with_body = client.post("/predict/customer.churn", json={"tenant_id": "t-body"})
    assert with_body.status_code != 400


@pytest.mark.parametrize("env", ["production", "staging"])
def test_production_requires_api_key(monkeypatch: pytest.MonkeyPatch, env: str) -> None:
    from linearml_erp.core.config import get_settings

    settings = get_settings()
    monkeypatch.setattr(settings, "environment", env)
    monkeypatch.setattr(settings.api, "api_key", None)

    with pytest.raises(RuntimeError, match="LINEAR_ML_API__API_KEY"):
        create_app()


@pytest.mark.parametrize("env", ["production", "staging"])
def test_production_tenant_is_required_and_header_derived(
    monkeypatch: pytest.MonkeyPatch,
    env: str,
) -> None:
    from linearml_erp.core.config import get_settings
    from linearml_erp.core.tenancy import TenantCtx

    class CapturingPredictor:
        ctx: TenantCtx | None = None

        def predict(self, _name: str, ctx: TenantCtx, _limit: int) -> list[dict[str, object]]:
            self.ctx = ctx
            return []

    settings = get_settings()
    monkeypatch.setattr(settings, "environment", env)
    monkeypatch.setattr(settings.api, "api_key", "s3cret")
    predictor = CapturingPredictor()
    monkeypatch.setattr("linearml_erp.core.serving.get_predictor", lambda: predictor)
    client = TestClient(create_app())
    auth = {"Authorization": "Bearer s3cret"}

    body_only = client.post(
        "/predict/customer.churn",
        json={"tenant_id": "body-tenant", "company_id": "body-company"},
        headers=auth,
    )
    assert body_only.status_code == 400

    header_scoped = client.post(
        "/predict/customer.churn",
        json={"tenant_id": "body-tenant", "company_id": "body-company"},
        headers={
            **auth,
            "X-Tenant-Id": "header-tenant",
            "X-Company-Id": "header-company",
        },
    )
    assert header_scoped.status_code == 200
    assert predictor.ctx is not None
    assert predictor.ctx.tenant_id == "header-tenant"
    assert predictor.ctx.company_id == "header-company"


def test_request_payload_bounds_return_422() -> None:
    client = TestClient(create_app())

    assert client.post("/predict/customer.churn", json={"limit": 0}).status_code == 422
    assert client.post("/predict/customer.churn", json={"limit": 5001}).status_code == 422
    assert (
        client.post(
            "/predict/customer.churn", json={"records": [{} for _ in range(5001)]}
        ).status_code
        == 422
    )
    assert client.post("/train/customer.churn", json={"epochs": 0}).status_code == 422
    assert client.post("/train/customer.churn", json={"epochs": 201}).status_code == 422


def test_train_promotion_invalidates_only_target_scope(monkeypatch: pytest.MonkeyPatch) -> None:
    from types import SimpleNamespace
    from unittest.mock import Mock

    from linearml_erp.core.tenancy import TenantCtx

    predictor = Mock()
    monkeypatch.setattr("linearml_erp.core.serving.get_predictor", lambda: predictor)
    monkeypatch.setattr(
        "linearml_erp.core.registry_tasks.get_task",
        lambda _name: SimpleNamespace(
            run_training=lambda *_a, **_k: SimpleNamespace(
                promoted=True, metrics={"auc": 0.9}, run_id="r1", promotion={}
            )
        ),
    )

    with TestClient(create_app()) as client:
        resp = client.post(
            "/train/customer.churn",
            json={"epochs": 2},
            headers={"X-Tenant-Id": "tenant-a", "X-Company-Id": "comp-1"},
        )
    assert resp.status_code == 200
    expected_scope = TenantCtx(tenant_id="tenant-a", company_id="comp-1").artifact_scope
    predictor.invalidate.assert_called_once_with("customer.churn", scope=expected_scope)


def test_lifespan_disposes_db_engine_on_shutdown(monkeypatch: pytest.MonkeyPatch) -> None:
    from unittest.mock import Mock

    from linearml_erp.core import db

    disposed = Mock()
    monkeypatch.setattr(db, "dispose_engine", disposed)

    with TestClient(create_app()):
        disposed.assert_not_called()
    disposed.assert_called_once()


def test_dispose_engine_is_noop_when_uninitialized_and_disposes_when_cached(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    from unittest.mock import Mock

    from linearml_erp.core import db

    db.get_engine.cache_clear()
    fake_engine = Mock()
    created = 0

    def fake_create_engine(*_a, **_k):
        nonlocal created
        created += 1
        return fake_engine

    monkeypatch.setattr(db, "create_engine", fake_create_engine)

    # Calling dispose_engine before any DB use must NOT lazily create an engine.
    db.dispose_engine()
    assert created == 0
    fake_engine.dispose.assert_not_called()

    # Once initialized, dispose_engine clears cache and disposes the engine.
    assert db.get_engine() is fake_engine
    assert created == 1
    db.dispose_engine()
    fake_engine.dispose.assert_called_once()
    assert db.get_engine.cache_info().currsize == 0


def test_oversized_body_is_refused() -> None:
    from linearml_erp.api.app import MAX_REQUEST_BYTES

    client = TestClient(create_app())

    response = client.post(
        "/predict/customer.churn",
        content=b" " * (MAX_REQUEST_BYTES + 1),
        headers={"Content-Type": "application/json"},
    )

    assert response.status_code == 413


@pytest.mark.parametrize(
    ("error", "status", "code"),
    [("untrained", 409, "model_not_trained"), ("database", 503, "data_unavailable")],
)
def test_predict_says_what_is_missing(
    monkeypatch: pytest.MonkeyPatch, error: str, status: int, code: str
) -> None:
    from unittest.mock import Mock

    from linearml_erp.core.base_task import ModelNotTrained
    from linearml_erp.core.db import DatabaseUnavailable

    raised = {"untrained": ModelNotTrained("Train it first."), "database": DatabaseUnavailable("x")}
    monkeypatch.setattr(
        "linearml_erp.core.serving.get_predictor",
        lambda: Mock(predict=Mock(side_effect=raised[error])),
    )
    response = TestClient(create_app()).post("/predict/customer.churn", json={})
    assert response.status_code == status
    assert response.json()["detail"]["code"] == code


def test_settings_resolve_railway_staging_environment(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    from linearml_erp.core.config import Settings

    for var in (
        "LINEAR_ML_ENVIRONMENT",
        "APP_ENV",
        "GO_ENV",
        "ENVIRONMENT",
        "RAILWAY_ENVIRONMENT_NAME",
    ):
        monkeypatch.delenv(var, raising=False)
    monkeypatch.setenv("RAILWAY_ENVIRONMENT", "staging")
    assert Settings(_env_file=None).environment == "staging"


def test_busy_predict_pool_returns_503_with_retry_after(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    from linearml_core.predict_workers import CapacityBusyError, PredictWorkers

    async def always_busy(self, *_args, **_kwargs):
        raise CapacityBusyError("worker capacity is busy")

    monkeypatch.setattr(PredictWorkers, "run", always_busy)
    with TestClient(create_app()) as client:
        response = client.post("/predict/customer.churn", json={})
    assert response.status_code == 503
    assert response.headers.get("Retry-After") == "1"
    assert response.json()["detail"]["code"] == "predict_busy"


def test_lone_surrogate_in_json_body_returns_422_not_500() -> None:
    with TestClient(create_app()) as client:
        response = client.post(
            "/predict/customer.churn",
            content=b'{"tenant_id": "\\ud800", "limit": 0}',
            headers={"Content-Type": "application/json"},
        )
    assert response.status_code == 422
