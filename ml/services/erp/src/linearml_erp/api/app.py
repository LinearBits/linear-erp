"""FastAPI serving app.

Every registered task auto-exposes ``POST /predict/{task}`` and
``POST /train/{task}``. Those endpoints require a shared-secret bearer token
(``settings.api.api_key``). Production derives tenant scope exclusively from
trusted ERP headers (``X-Tenant-Id`` / ``X-Company-Id``); development retains
the request-body fallback. Predictions use the latest trained model.

``/tasks`` is the task catalogue the ML hub reads. ``/healthz``/``/readyz``
are added via ``linearml_core.serving`` for uniform compose healthchecks
alongside pad and resume; unlike pad's artifact-baked readiness gate, ERP
trains per-tenant on demand, so readiness here means "the task registry
loaded", not "a model is trained".
"""

# NOTE: no ``from __future__ import annotations`` here. FastAPI resolves the
# handler/body type hints at route-registration time, and the request models are
# defined locally inside ``create_app`` — string annotations (PEP 563) would not
# resolve from module globals and every param would be mis-read as a query field.

from typing import Any

DEFAULT_TRAIN_TIMEOUT_S = 900.0
# Room for a full 5000-record predict request.
MAX_REQUEST_BYTES = 8 * 1024 * 1024


def create_app() -> Any:
    import asyncio
    from collections.abc import Callable
    from concurrent.futures import ThreadPoolExecutor
    from contextlib import asynccontextmanager
    from threading import BoundedSemaphore

    from fastapi import Depends, FastAPI, HTTPException, Request, status
    from linearml_core.auth import make_api_key_dependency, require_production_api_key
    from linearml_core.contracts import ServiceEndpoint, ServiceManifest, add_manifest_route
    from linearml_core.errors import error_detail
    from linearml_core.metrics import add_metrics_route
    from linearml_core.middleware import BodySizeLimitMiddleware, RequestIdMiddleware
    from linearml_core.openapi import docs_urls
    from linearml_core.serving import (
        DEFAULT_PREDICT_TIMEOUT_S,
        add_health_routes,
    )
    from pydantic import BaseModel, Field

    from linearml_erp import __version__
    from linearml_erp.core.base_task import ModelNotTrained
    from linearml_erp.core.config import get_settings
    from linearml_erp.core.db import DatabaseUnavailable, dispose_engine
    from linearml_erp.core.logging import get_logger
    from linearml_erp.core.registry_tasks import all_tasks, by_domain, get_task
    from linearml_erp.core.serving import get_predictor
    from linearml_erp.core.tenancy import TenantCtx

    log = get_logger("linearml_erp.api")
    predictor = get_predictor()
    service_settings = get_settings()
    is_production = service_settings.environment.strip().casefold() in {"prod", "production"}

    require_production_api_key(
        service_settings.environment,
        service_settings.api.api_key,
        env_name="LINEAR_ML_API__API_KEY",
    )
    if not service_settings.api.api_key:
        log.warning(
            "api.auth_disabled",
            detail="LINEAR_ML_API__API_KEY unset — /predict and /train are UNAUTHENTICATED",
        )
    # Callable so tests can monkeypatch settings.api.api_key after create_app.
    require_api_key = make_api_key_dependency(lambda: get_settings().api.api_key)

    class PredictRequest(BaseModel):
        tenant_id: str | None = None
        company_id: str | None = None
        limit: int = Field(default=50, ge=1, le=5000)
        # When provided, score these feature rows online instead of pulling the
        # latest ERP data (useful for real-time inference, e.g. payment fraud).
        records: list[dict[str, Any]] | None = Field(default=None, max_length=5000)

    class TrainRequest(BaseModel):
        tenant_id: str | None = None
        company_id: str | None = None
        epochs: int | None = Field(default=None, ge=1, le=200)
        promote_scaffold: bool = False

    def resolve_ctx(
        request: Request, body_tenant: str | None, body_company: str | None
    ) -> TenantCtx:
        """Trusted headers win over body; enforce tenant when configured."""
        cfg = get_settings().api
        header_tenant = (request.headers.get(cfg.tenant_header) or "").strip() or None
        header_company = (request.headers.get(cfg.company_header) or "").strip() or None
        if is_production:
            if not header_tenant:
                raise HTTPException(
                    status_code=status.HTTP_400_BAD_REQUEST,
                    detail=f"{cfg.tenant_header} header is required",
                )
            return TenantCtx(tenant_id=header_tenant, company_id=header_company)
        tenant_id = header_tenant or body_tenant
        company_id = header_company or body_company
        if cfg.require_tenant and not tenant_id:
            raise HTTPException(
                status_code=status.HTTP_400_BAD_REQUEST, detail="tenant scope required"
            )
        return TenantCtx.resolve(tenant_id, company_id)

    slots = {"predict": BoundedSemaphore(8), "train": BoundedSemaphore(1)}
    workers = ThreadPoolExecutor(max_workers=9, thread_name_prefix="erp-ml")

    @asynccontextmanager
    async def lifespan(_app: FastAPI):
        try:
            yield
        finally:
            workers.shutdown(wait=False, cancel_futures=True)
            dispose_engine()

    async def run_work(operation: str, work: Callable[[], Any], timeout: float) -> Any:
        capacity = slots[operation]
        if not capacity.acquire(blocking=False):
            raise HTTPException(
                status_code=503,
                detail=error_detail(f"{operation}_busy", f"{operation} capacity is busy"),
                headers={"Retry-After": "1"},
            )
        try:
            worker = workers.submit(work)
        except RuntimeError as exc:
            capacity.release()
            raise HTTPException(status_code=503, detail="service is shutting down") from exc
        # HTTP cancellation cannot stop a running model; hold its slot until it exits.
        worker.add_done_callback(lambda _future: capacity.release())
        result = asyncio.wrap_future(worker)
        result.add_done_callback(lambda future: None if future.cancelled() else future.exception())
        return await asyncio.wait_for(asyncio.shield(result), timeout=timeout)

    app = FastAPI(
        title="linear-ml-erp serving",
        version=__version__,
        description="TensorFlow ML backend for LinearBits ERP — all 34 use-cases.",
        lifespan=lifespan,
        **docs_urls(service_settings.environment),
    )
    app.add_middleware(BodySizeLimitMiddleware, max_bytes=MAX_REQUEST_BYTES)
    app.add_middleware(RequestIdMiddleware)
    api_key_present = bool((service_settings.api.api_key or "").strip())
    metrics_deps = [Depends(require_api_key)] if api_key_present else None
    add_metrics_route(app, service="linearml-erp", dependencies=metrics_deps)

    @app.get("/tasks", tags=["meta"], dependencies=[Depends(require_api_key)])
    def tasks() -> dict[str, Any]:
        return {"domains": by_domain(), "tasks": [get_task(n).info() for n in all_tasks()]}

    def _ready() -> dict[str, Any]:
        # Unlike pad, ERP trains per-tenant on demand rather than shipping
        # baked artifacts, so readiness means "the task registry loaded"
        # rather than "at least one model is trained".
        n = len(all_tasks())
        return {"ready": n > 0, "n_tasks": n}

    add_health_routes(app, service="linearml-erp", ready=_ready)
    add_manifest_route(
        app,
        ServiceManifest(
            service="linearml-erp",
            version=__version__,
            application="erp",
            description="Training and inference capabilities for LinearBits ERP tasks.",
            owner="LinearBits",
            capabilities=tuple(sorted(all_tasks())),
            endpoints=(
                ServiceEndpoint(name="manifest", method="GET", path="/manifest"),
                ServiceEndpoint(name="liveness", method="GET", path="/healthz"),
                ServiceEndpoint(name="readiness", method="GET", path="/readyz"),
                ServiceEndpoint(name="tasks", method="GET", path="/tasks"),
                ServiceEndpoint(name="predict", method="POST", path="/predict/{task}"),
                ServiceEndpoint(name="train", method="POST", path="/train/{task}"),
            ),
        ),
    )

    def _make_predict(task_name: str):
        async def handler(req: PredictRequest, request: Request) -> dict[str, Any]:
            ctx = resolve_ctx(request, req.tenant_id, req.company_id)

            def _run() -> dict[str, Any]:
                if req.records is not None:
                    preds = predictor.predict_records(task_name, req.records, ctx)
                else:
                    preds = predictor.predict(task_name, ctx, req.limit)
                return {"task": task_name, "predictions": preds}

            try:
                return await run_work("predict", _run, DEFAULT_PREDICT_TIMEOUT_S)
            except TimeoutError as exc:
                log.warning("predict.timeout", task=task_name)
                raise HTTPException(
                    status_code=504,
                    detail=error_detail("predict_timeout", "predict timed out"),
                ) from exc
            except HTTPException:
                raise
            except ModelNotTrained as exc:
                raise HTTPException(
                    status_code=status.HTTP_409_CONFLICT,
                    detail=error_detail("model_not_trained", str(exc)),
                ) from exc
            except DatabaseUnavailable as exc:
                log.warning("predict.no_data", task=task_name, error=str(exc))
                raise HTTPException(
                    status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
                    detail=error_detail(
                        "data_unavailable", "the ERP data could not be read, or there is none yet"
                    ),
                ) from exc
            except ValueError as exc:
                log.warning("predict.bad_request", task=task_name, error=str(exc))
                raise HTTPException(
                    status_code=422,
                    detail=error_detail("invalid_payload", str(exc)),
                ) from exc
            except Exception as exc:
                log.warning("predict.failed", task=task_name, error=str(exc))
                raise HTTPException(
                    status_code=500,
                    detail=error_detail("predict_failed", "predict failed — see server logs"),
                ) from exc

        return handler

    def _make_train(task_name: str):
        async def handler(req: TrainRequest, request: Request) -> dict[str, Any]:
            ctx = resolve_ctx(request, req.tenant_id, req.company_id)
            overrides = {"epochs": req.epochs} if req.epochs else {}

            def _run() -> dict[str, Any]:
                result = get_task(task_name).run_training(
                    ctx,
                    promote_scaffold=req.promote_scaffold,
                    **overrides,
                )
                if result.promoted:
                    predictor.invalidate(task_name, scope=ctx.artifact_scope)
                return {
                    "task": task_name,
                    "metrics": result.metrics,
                    "run_id": result.run_id,
                    "promoted": result.promoted,
                    "promotion": result.promotion,
                }

            try:
                # Train can be long; allow 15 minutes before the request is abandoned.
                return await run_work("train", _run, DEFAULT_TRAIN_TIMEOUT_S)
            except TimeoutError as exc:
                log.warning("train.timeout", task=task_name)
                raise HTTPException(
                    status_code=504,
                    detail=error_detail("train_timeout", "train timed out"),
                ) from exc
            except HTTPException:
                raise
            except DatabaseUnavailable as exc:
                log.warning("train.no_data", task=task_name, error=str(exc))
                raise HTTPException(
                    status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
                    detail=error_detail(
                        "data_unavailable", "the ERP data could not be read, or there is none yet"
                    ),
                ) from exc
            except ValueError as exc:
                log.warning("train.bad_request", task=task_name, error=str(exc))
                raise HTTPException(
                    status_code=422,
                    detail=error_detail("invalid_payload", str(exc)),
                ) from exc
            except Exception as exc:
                log.warning("train.failed", task=task_name, error=str(exc))
                raise HTTPException(
                    status_code=500,
                    detail=error_detail("train_failed", "train failed — see server logs"),
                ) from exc

        return handler

    predict_auth = [Depends(require_api_key)]
    # Separate dependency instance so train can later grow a distinct scope/key.
    train_auth = [Depends(make_api_key_dependency(lambda: get_settings().api.api_key))]
    for name, cls in all_tasks().items():
        app.add_api_route(
            f"/predict/{name}",
            _make_predict(name),
            methods=["POST"],
            name=f"predict {name}",
            tags=[cls.domain],
            dependencies=predict_auth,
        )
        app.add_api_route(
            f"/train/{name}",
            _make_train(name),
            methods=["POST"],
            name=f"train {name}",
            tags=[cls.domain],
            dependencies=train_auth,
        )

    return app
