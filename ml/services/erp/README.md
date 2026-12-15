# linear-ml-erp — CPU-first ML backend for LinearBits ERP

A standalone, heavily-modular Python service that reads the ERP's Postgres data,
trains classical CPU models or optional **TensorFlow** models for **all 34 ML
use-cases**, tracks/serves them, and writes predictions back for the ERP to consume.

Every idea is a **task** with the exact same lifecycle
(`prepare_data -> build_model -> train -> evaluate -> predict -> register`), so
the codebase stays uniform and adding a new model is trivial.

## Why it's organized this way

- `src/linearml_erp/core/` — the shared foundation (DB access, features, model
  archetypes, MLflow tracking/registry, serving, evaluation, monitoring,
  write-back, and the `BaseTask` contract + auto-discovery registry).
- `src/linearml_erp/tasks/<domain>/<task>.py` — one concise module per idea. It
  declares its SQL + features and picks a model archetype; all the heavy
  lifecycle logic is inherited from a task-type base class. That keeps each of
  the 34 tasks small and identical in shape.
- `src/linearml_erp/api/` — FastAPI app that auto-exposes `POST /predict/{task}`
  for every registered task.
- `src/linearml_erp/pipelines/` — Prefect flows to train/score on a schedule.
- `src/linearml_erp/ui/` — Streamlit **hub**: a multi-page front door over all 34
  tasks (`app.py` = Home; `pages/` = Tasks, Task Detail, Predictions, Predict,
  Monitoring). Non-UI logic lives in `ui/lib.py` (pure + unit-tested).
- `src/linearml_erp/labeling/` — Label Studio integration for vision/NLP tasks.

## Open-source stack

TensorFlow / Keras 3, TF Recommenders, TF Decision Forests, TF Probability,
TF Hub, KerasNLP, KerasCV, TFLite/TF.js · FastAPI · MLflow · Prefect · Label
Studio · Streamlit · Evidently · Pandera · Hydra · SQLAlchemy · uv.

## Quickstart

Run everything from the ERP workspace root (`linear-erp/ml/`). Keep `linear-bits` as a sibling checkout for the shared core package; see [workspace setup](../../README.md) for native and Docker commands:

```bash
uv sync --package linearml-erp --extra all --extra tf   # venv + everything incl. TensorFlow

# Tasks read the real ERP Postgres by default and FAIL CLOSED if it's
# unreachable. To explore the stack with no DB, set LINEAR_ML_USE_SYNTHETIC=true
# (off by default — we never silently train on fake data).
uv run linear-ml-erp list                                   # list all 34 tasks
uv run linear-ml-erp train forecasting.demand_forecast      # train one
uv run linear-ml-erp train customer.churn \
  --estimator classification.hist_gradient_boosting          # CPU classical variant
uv run linear-ml-erp score forecasting.demand_forecast      # batch predict + write back
uv run linear-ml-erp serve --port 8093                      # FastAPI at :8093
uv run linear-ml-erp ui                                     # Streamlit ops console
```

Label Studio uses the separate [labeling environment](../../tooling/labeling/README.md).
Run its `label init` and `label sync` commands with `uv run --project tooling/labeling`
from the ML workspace root; its NumPy 2.2 dependencies stay isolated from ERP.

Light install (no TensorFlow — good for just browsing/serving metadata):

```bash
uv sync --package linearml-erp
uv run linear-ml-erp list
```

Install `linearml-erp[hpo]` for Optuna searches and `linearml-erp[tf]` only for
the optional neural archetypes; all classical training remains in the base
package.

Tabular classification/regression, clustering, and anomaly tasks accept compatible
variations from `GET /api/v1/model-zoo` through `--estimator`. Forecasting additionally
supports `forecast.seasonal_naive`, `forecast.ridge_direct`, and
`forecast.hist_gradient_boosting_direct`. These paths need no TensorFlow or GPU, fit
only on the training partition, evaluate on temporal/test holdouts, and persist as
portable joblib artifacts. Use `--cpu-threads 1` (the default) and `max_rows` in task
config to keep laptop/CI training bounded. See
[`docs/classical-ml-platform.md`](../../docs/classical-ml-platform.md).

## The UI hub (Streamlit)

`uv run linear-ml-erp ui` (needs the `ui` extra: `uv sync --package linearml-erp --extra ui` or `--extra all`) launches
a single multi-page console at `http://localhost:8501` that serves both
audiences:

- **Home** — status tiles (tasks, trained, DB reachable, data/writeback mode), a
  by-domain chart, and one-click links to the specialist dashboards.
- **Tasks** (operator) — searchable/filterable catalog of all 34 models.
- **Task Detail** (operator) — train, score-preview, drift, version history +
  metrics, and a deep-link into MLflow.
- **Predictions** (business) — browse outputs stored in the `ml` schema with
  filters, distribution charts, and CSV export.
- **Predict** (both) — score the latest ERP data or your own JSON rows on demand.
- **Monitoring** (operator) — Evidently data-drift per trained task.

Deep-links (MLflow/Prefect/Label Studio/MinIO/API) are configured via
`LINEAR_ML_UI__*` and default to `localhost:<port>` so they open from your
browser. In Docker these are set to `localhost` on the `ui` service (the
Docker-internal `mlflow:5000` etc. names are only used server-side). The hub has
no built-in auth: run it inside the trusted network / behind the ERP's SSO.

## Data, tenancy & safety

- Reads Postgres through a dedicated **read-only** role; always scoped by
  `tenant_id` + `company_id`. Every connection also sets the ERP's RLS GUCs
  (`app.tenant_id`), so row-level security applies to the ML reader too. It never
  mutates business tables. Pooled reads across every tenant
  (`LINEAR_ML_DB__POOLED_BYPASS_RLS=true`, off by default) need a read-only role
  with `BYPASSRLS`: no session setting crosses tenants, and the reader refuses a
  role that does not bypass row-level security.
- **Fails closed:** if the DB is unreachable, tasks error out rather than
  fabricate data. Synthetic mode is explicit opt-in (`LINEAR_ML_USE_SYNTHETIC`).
- Predictions land in the Python-owned `ml` schema by default. Set
  `LINEAR_ML_WRITE_TO_ERP=true` (with a **writable** role) to route them into the
  ERP's own tables via opt-in adapters: `ai_predictions`, `customers.ai_segment*`,
  and pgvector `embedding` columns. Forecasts always stay in the `ml` schema.
  Adapter failures fall back to the safe `ml` schema so a read-only deployment
  can never crash a scoring run.

## Serving & the ERP

- `POST /predict/{task}` and `POST /train/{task}` are protected by a shared
  secret (`LINEAR_ML_API__API_KEY`, sent as `Authorization: Bearer …`). Tenant
  scope is taken from trusted `X-Tenant-Id` / `X-Company-Id` headers; set
  `LINEAR_ML_API__REQUIRE_TENANT=true` to refuse pooled all-tenant scoring.
- The Go side calls in through `backend/internal/platform/mlclient`, which
  forwards the request's tenant scope and degrades gracefully (returns
  `ErrNotConfigured`) when `ML_SERVICE_BASE_URL` is unset — so the ERP keeps
  using its existing heuristics until the ML service is wired up.

## Task maturity / scaffold status

All 34 tasks share the same lifecycle and are runnable end-to-end (against real
data or synthetic). **13 mature** tasks have SQL rewritten and validated against
the live ERP schema (`MATURE_TASKS` in `core/maturity.py`); Prefect nightly
trains only those. The other **21** are archetype scaffolds (`SCAFFOLD_TASKS`):
correct shape and model, with SQL to tighten against your columns before
production use (`train-all --all`).

| Tier | Count | Default nightly |
|---|---|---|
| Mature | 13 | yes |
| Scaffold | 21 | opt-in `--all` |

See `docs/training-jobs.md` (Scaffold status) and `docs/ML_IMPLEMENTATION_PLAN.md`.

## The 34 tasks

Run `make list-tasks` (or `linear-ml-erp list`) to see them grouped by domain:
forecasting, recommendations, customer, pricing, anomaly, vision, nlp, ops,
people. See the plan for the full mapping of technique -> tables -> output.
