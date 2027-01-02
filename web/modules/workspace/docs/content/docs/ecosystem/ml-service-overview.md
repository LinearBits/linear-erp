---
sidebar_position: 5
---

# ERP ML Service Overview

`linearml-erp` (`ml/services/erp/`, built on `linearml-core` from `../linear-bits/ml/packages/core`) is an optional Python `3.12` (`uv`) service that trains CPU-friendly forecasting, classification, regression, clustering, anomaly, and recommendation models on ERP PostgreSQL data and stores predictions in `erp.ml_predictions`.

## Pipeline Architecture

```text
ERP PostgreSQL (read-only role, RLS app.tenant_id)
  -> prepare_data -> build_model -> train -> evaluate -> register (MLflow) -> predict
  -> erp.ml_predictions + FastAPI HTTP API (:8093)
```

## Key Operational Properties

- **Fail-Closed Data Access**: Reads through a read-only PostgreSQL role scoped per tenant/company. Synthetic training data is disabled unless `LINEAR_ML_USE_SYNTHETIC=true`.
- **Safe Write-Back (`LINEAR_ML_WRITE_TO_ERP`)**: Disabled by default (`false`). All forecasts stay in `erp.ml_predictions`; the Go `ai` module exposes stored predictions at `GET /api/v1/ai/predictions`.
- **HTTP API (`:8093`) & Web Console (`:8501`)**: `serve` exposes `/healthz`, `/readyz`, `/manifest`, `/tasks`, `/predict/{task}`, and `/train/{task}` guarded by `LINEAR_ML_API__API_KEY` and `X-Tenant-Id` (capped at 8 concurrent predictions and 1 training run). `ui` launches the monitoring and prediction explorer console.
- **CLI (`uv run linear-ml-erp`)**: Supports `list`, `info`, `train`, `train-all`, `score`, `monitor`, `export` (TFLite), `register-models`, `serve`, `ui`, and `label init/sync`.
