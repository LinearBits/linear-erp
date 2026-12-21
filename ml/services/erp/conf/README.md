# Configs

- `config.yaml` — shared defaults (seed, splits, tenant scope, MLflow experiment).
- `task/<name>.yaml` — one file per task (34), named by full task name
  (e.g. `forecasting.demand_forecast.yaml`). Each holds the task's
  hyper-parameters that map onto `TaskConfig` (`epochs`, `batch_size`,
  `learning_rate`, `val_split`, `test_split`, `seed`, `params`). These are
  generated from each task's `default_config`, so they stay in sync with code.

Everything here is also settable via CLI flags, e.g.:

```bash
linear-ml-erp train forecasting.demand_forecast --epochs 12 --batch-size 256
```

Runtime/service settings (DB URL, MLflow URI, tenant defaults) come from
environment variables or `.env`, not from these files. See
[Configuration](../README.md#configuration) and
[`config.py`](../src/linearml_erp/core/config.py).
