# linear-ml-erp

A Python service that learns from ERP data and predicts what comes next: demand, churn, stockouts, prices and more. It reads the ERP's PostgreSQL tables, trains models on a CPU, serves them over HTTP and writes predictions back for reports and automations to use.

It offers 34 **tasks**. A task is one prediction problem, such as `forecasting.demand_forecast`. Every task has the same steps, so learning one teaches you all of them:

```mermaid
flowchart LR
  db[("ERP tables<br>read-only role")] --> prepare["prepare_data"]
  prepare --> build["build_model"] --> train["train"] --> evaluate["evaluate"]
  evaluate --> register["register<br>MLflow"]
  register --> predict["predict"]
  predict --> out[("erp.ml_predictions")]
  predict --> api["HTTP API"]
```

- [Quick start](#quick-start)
- [Tasks](#tasks)
- [Commands](#commands)
- [HTTP API](#http-api)
- [Web console](#web-console)
- [Configuration](#configuration)
- [Data and safety](#data-and-safety)
- [Choose a model](#choose-a-model)
- [Code layout](#code-layout)
- [Add a task](#add-a-task)
- [Tests](#tests)
- [Troubleshooting](#troubleshooting)

## Quick start

Run everything from the workspace root, `linear-erp/ml`, with `linear-bits` checked out beside `linear-erp`. You need [uv](https://docs.astral.sh/uv/); it selects Python 3.12.

```bash
uv sync --package linearml-erp --extra all --extra tf
uv run linear-ml-erp list
```

To try a task without a database, use generated data. This setting is off by default, so the service never trains on made-up data by accident.

```bash
LINEAR_ML_USE_SYNTHETIC=true uv run linear-ml-erp train customer.churn \
  --estimator classification.hist_gradient_boosting
```

To use real data, copy the example settings, fill in the database URL, then train, score and serve:

```bash
cp services/erp/.env.example .env
uv run linear-ml-erp train forecasting.demand_forecast
uv run linear-ml-erp score forecasting.demand_forecast
uv run linear-ml-erp serve
```

The API listens on `http://127.0.0.1:8093`. `GET /readyz` answers once the tasks have loaded.

### Smaller installs

The base package lists tasks and trains the classical models. Add only the extras you need:

| Extra | Adds |
| --- | --- |
| none | Command line tool, database access, MLflow tracking and the classical models |
| `tf` | TensorFlow, for the neural models |
| `api` | The HTTP server |
| `ui` | The web console |
| `orchestration` | Prefect flows |
| `vector`, `embeddings` | Similarity search and text embeddings |
| `monitoring` | Drift reports and data validation |
| `hpo` | Optuna hyperparameter search |
| `polars` | The Polars data frame library |
| `all` | Everything above except `tf` |

```bash
uv sync --package linearml-erp --extra api
```

## Tasks

| Domain | Task | Predicts | Tier |
| --- | --- | --- | --- |
| `anomaly` | `ap_anomaly` | Unusual payables and expenses | Scaffold |
| | `payment_fraud` | Fraudulent payments | Scaffold |
| | `pos_fraud` | Unusual cashier sessions | Scaffold |
| | `shrinkage_anomaly` | Unusual stock losses | Scaffold |
| `customer` | `churn` | Whether a customer stops buying | Mature |
| | `lead_scoring` | Whether a lead converts | Mature |
| | `ltv` | Customer lifetime value | Mature |
| | `segmentation` | Customer groups by buying pattern | Mature |
| `forecasting` | `cashflow_forecast` | Daily net cash position | Mature |
| | `demand_forecast` | Demand for a product | Mature |
| | `revenue_forecast` | Daily revenue per location | Mature |
| | `staffing_forecast` | Daily transaction volume, to plan staff | Scaffold |
| | `stockout_prediction` | Whether a product runs out soon | Mature |
| `nlp` | `auto_categorization` | A category from free text | Scaffold |
| | `semantic_search` | Product embeddings for similarity search | Scaffold |
| | `sentiment` | Sentiment of customer feedback | Scaffold |
| | `ticket_triage` | The queue a support ticket belongs to | Scaffold |
| `ops` | `delivery_eta` | Delivery time in minutes | Mature |
| | `predictive_maintenance` | Asset failure within a period | Scaffold |
| | `supplier_leadtime` | Purchase order lead time in days | Scaffold |
| | `yield_prediction` | Manufacturing yield per work order | Scaffold |
| `people` | `attrition` | Employee attrition risk | Mature |
| | `resume_matching` | Candidate and job matches | Scaffold |
| `pricing` | `markdown_optimization` | Sell-through against markdown | Scaffold |
| | `price_elasticity` | Demand against price | Mature |
| | `promo_uplift` | Extra sales from a promotion | Scaffold |
| `recommendations` | `market_basket` | Products bought together | Mature |
| | `next_best_offer` | Whether a customer takes an offer | Scaffold |
| | `personalized_recs` | Products for a customer | Mature |
| | `reorder_timing` | Days until a customer's next order | Scaffold |
| `vision` | `image_tagging` | Tags for product photos | Scaffold |
| | `invoice_ocr` | The type of a scanned document | Scaffold |
| | `produce_recognition` | Produce at the till | Scaffold |
| | `qc_vision` | Visual defects | Scaffold |

**Mature** (30) means the task's SQL is checked against the ERP schema. The nightly flow and `train-all` run only these. **Scaffold** (4) holds the image-dataset vision tasks, which have no ERP SQL query and require labeled image corpora. A scaffold candidate is not promoted unless you pass `--promote-scaffold`. The lists are in [`maturity.py`](src/linearml_erp/core/maturity.py).

## Commands

Prefix each with `uv run linear-ml-erp`. Add `--help` to a command for its options.

| Command | What it does |
| --- | --- |
| `list` | Lists the tasks by domain |
| `info <task>` | Shows one task's features and settings |
| `train <task>` | Trains, evaluates and registers a candidate. Useful options: `--epochs`, `--batch-size`, `--estimator`, `--cpu-threads`, `--hpo` |
| `train-all` | Trains the 30 mature tasks. `--all` trains all 34. Exits with 1 when one fails |
| `score <task>` | Predicts for the latest data and stores the result. `--no-write` only shows it |
| `monitor <task>` | Compares current data with the training data and reports drift |
| `export <task>` | Exports a vision model for a device, as TFLite. `--fmt tfjs` needs the `tensorflowjs` package, which no extra installs |
| `register-models` | Registers trained models in MLflow |
| `serve` | Runs the HTTP API. `--host`, `--port`, `--reload` |
| `ui` | Opens the web console |
| `label init`, `label sync` | Manage labeling projects. Run these from the [labeling environment](../../tooling/labeling/README.md) |
| `version` | Prints the version |

`train`, `score` and `monitor` take `--tenant` and `--company` to limit the data they read.

[`flows.py`](src/linearml_erp/pipelines/flows.py) defines Prefect schedules: train at night, score every hour and check drift every day.

## HTTP API

| Endpoint | Purpose |
| --- | --- |
| `GET /healthz` | The process is running |
| `GET /readyz` | The tasks have loaded |
| `GET /manifest` | What this service offers |
| `GET /tasks` | Every task with its details |
| `POST /predict/{task}` | Predict for the latest ERP rows, or for rows you send in `records` |
| `POST /train/{task}` | Train a candidate |

```bash
curl -X POST http://127.0.0.1:8093/predict/customer.churn \
  -H "Authorization: Bearer $LINEAR_ML_API__API_KEY" \
  -H "X-Tenant-Id: <tenant id>" \
  -H "Content-Type: application/json" \
  -d '{"limit": 10}'
```

- **Authentication.** `/tasks`, `/predict` and `/train` need the shared secret in `LINEAR_ML_API__API_KEY`, sent as a bearer token. Without a secret, a development server accepts every request and logs a warning. A production server refuses to start.
- **Tenant.** The `X-Tenant-Id` and `X-Company-Id` headers win over the request body. Production always requires `X-Tenant-Id`. Elsewhere, set `LINEAR_ML_API__REQUIRE_TENANT=true` to require a tenant.
- **Limits.** Eight predictions and one training run may be active at once. Further requests get `503` with `Retry-After`.
- **Other answers.** `409` means the task has no trained model for this tenant yet. `503` with `data_unavailable` means the ERP data could not be read, or there is none.

The ERP does not call this API. It is there for your own integrations, or you can read the stored predictions from the database.

## Web console

```bash
uv run linear-ml-erp ui
```

The console opens at `http://localhost:8501`. It needs the `ui` extra.

| Page | Use it to |
| --- | --- |
| Home | See how many tasks are trained, whether the database is reachable, and open related tools |
| Hub Overview | Check the state of the wider ML services |
| Tasks | Search and filter the 34 tasks |
| Task Detail | Train, preview scores, check drift and compare versions |
| Predictions | Browse, chart and export stored predictions |
| Predict | Score the latest data or your own JSON rows |
| Monitoring | See drift for each trained task |

The console has no sign-in of its own. Run it only on a trusted network, or behind a proxy that handles sign-in.

## Configuration

Settings are environment variables that start with `LINEAR_ML_`. Two underscores separate a group from its setting. A `.env` file in the directory you run from is read too. [`.env.example`](.env.example) lists the common ones.

| Setting | Default | Effect |
| --- | --- | --- |
| `LINEAR_ML_DB__URL` | `postgresql+psycopg://localhost:5432/linearbits` | The ERP database. Use a read-only role. |
| `LINEAR_ML_DB__ML_SCHEMA` | `erp` | The schema of the ERP tables and of `ml_predictions`, where predictions are stored |
| `LINEAR_ML_DB__POOLED_BYPASS_RLS` | `false` | Allows reads across all tenants, with a role that has `BYPASSRLS` |
| `LINEAR_ML_USE_SYNTHETIC` | `false` | Uses generated data when real data is missing |
| `LINEAR_ML_WRITE_TO_ERP` | `false` | Also writes predictions into ERP tables. Needs a writable role. |
| `LINEAR_ML_ENVIRONMENT` | `development` | `production` requires an API key and a tenant header |
| `LINEAR_ML_API__API_KEY` | none | Shared secret for the API |
| `LINEAR_ML_API__REQUIRE_TENANT` | `false` | Refuses requests that name no tenant |
| `LINEAR_ML_TENANT__DEFAULT_TENANT_ID` | none | Tenant to use when a command names none |
| `LINEAR_ML_MLFLOW__TRACKING_URI` | `http://localhost:5001` | MLflow server |
| `LINEAR_ML_VALIDATE_DATA` | `true` | Checks loaded data against each task's feature list |
| `LINEAR_ML_MONITOR_ON_SCORE` | `false` | Writes a drift report after every scoring run |
| `LINEAR_ML_CONF_DIR` | `services/erp/conf` | Task settings. See [conf](conf/README.md). |
| `LINEAR_ML_HOST` | `127.0.0.1` | Address the API binds to |
| `LINEAR_ML_UI__*` | `http://localhost:<port>` | Links the console shows to MLflow, Prefect, Label Studio, MinIO and the API |

## Data and safety

- **Read-only by default.** The service reads through a read-only role and never changes business tables. The host's migrations create `erp.ml_predictions`. The role that scores needs `INSERT` on that table; without it, results go to a Parquet file in the data directory.
- **Tenant scope.** Queries filter by tenant and company, and each connection sets `app.tenant_id` so PostgreSQL's row-level security applies as well. Reading across tenants needs `LINEAR_ML_DB__POOLED_BYPASS_RLS=true` and a read-only role with `BYPASSRLS`. The reader refuses a role without it.
- **No silent substitutes.** If the database cannot be reached, a task fails. It uses generated data only when you turn that on.
- **Writing to the ERP is optional.** With `LINEAR_ML_WRITE_TO_ERP=true`, predictions can go to `ai_predictions`, the customer segment columns and product embeddings. Forecasts always stay in `erp.ml_predictions`. If a write to an ERP table fails, the result goes to `erp.ml_predictions` instead, and if that fails too, to a Parquet file in the data directory.

## Choose a model

Tabular, clustering, anomaly and forecasting tasks accept `--estimator`. These models need no TensorFlow or GPU.

| Kind | Values |
| --- | --- |
| Classification | `classification.logistic_regression`, `classification.random_forest`, `classification.hist_gradient_boosting` and others |
| Regression | `regression.ridge`, `regression.random_forest`, `regression.hist_gradient_boosting` and others |
| Clustering | `clustering.mini_batch_kmeans`, `clustering.agglomerative`, `clustering.gaussian_mixture` |
| Anomaly | `anomaly.isolation_forest`, `anomaly.local_outlier_factor`, `anomaly.elliptic_envelope` |
| Forecasting | `forecast.seasonal_naive`, `forecast.ridge_direct`, `forecast.hist_gradient_boosting_direct` |

Some tasks also accept `auto`, which compares candidates on held-out data. The full list is in [`model_zoo.py`](https://github.com/LinearBits/linear-bits/blob/main/ml/packages/core/src/linearml_core/model_zoo.py).

Models are fitted on the training part of the data only and measured on held-out data. `--cpu-threads 1` is the default. Use it with `max_rows` in the task's settings to keep a laptop run short.

## Code layout

| Path under `src/linearml_erp/` | Contents |
| --- | --- |
| `core/` | Database access, features, model types, tracking, evaluation, monitoring, write-back and the shared task steps |
| `tasks/<domain>/<task>.py` | One module per task: its SQL, features and model type |
| `api/` | The HTTP API |
| `pipelines/` | Prefect flows |
| `ui/` | The web console. Logic that can be tested without a browser is in `lib.py` there |
| `labeling/` | The Label Studio integration for text and image tasks |

`core/` never imports a task, and tasks in different domains never import each other. `make ml-arch` checks both.

## Add a task

1. Create `src/linearml_erp/tasks/<domain>/<name>.py`. Copy a task of the same kind, such as [`churn.py`](src/linearml_erp/tasks/customer/churn.py).
2. Declare its SQL, its features and its default settings. Filter every query by tenant and company.
3. Add `conf/task/<domain>.<name>.yaml`.
4. List it under `SCAFFOLD_TASKS` in [`maturity.py`](src/linearml_erp/core/maturity.py). Move it to `MATURE_TASKS` once `tests/test_task_sql.py` covers its SQL.
5. Run the tests.

When you later change what a task's features or label mean, raise its `definition_version`. Models saved before the change then stop serving, and a new one does not have to beat their scores.

## Tests

From `linear-erp/ml`:

```bash
uv run ruff check .
uv run pytest services/erp
```

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| A task stops because the database cannot be reached | The service does not fall back to generated data | Check `LINEAR_ML_DB__URL`, or set `LINEAR_ML_USE_SYNTHETIC=true` to explore |
| `ModuleNotFoundError: tensorflow` | A neural model without the `tf` extra | Sync with `--extra tf`, or pass a classical `--estimator` |
| `uses an older definition of the task` | The task's features or label changed since the model was trained | Train the task again |
| `Cash flow cannot be forecast` | A payment in another currency has no exchange rate | Add the rate in the ERP, dated on or before the payment |
| `X-Tenant-Id header is required` | Production needs a tenant on every request | Send the header |
| `predict capacity is busy` | Eight predictions are already running | Retry after the delay in `Retry-After` |
| uv cannot find `linearml-core` | The host checkout is missing | Clone `linear-bits` beside `linear-erp` |

## License

[AGPL-3.0-or-later](LICENSE). See [NOTICE](NOTICE) for attribution.
