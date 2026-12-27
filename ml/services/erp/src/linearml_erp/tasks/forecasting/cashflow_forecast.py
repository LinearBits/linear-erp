"""forecasting.cashflow_forecast — daily net cash position (LSTM sequence)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TimeSeriesForecastTask

# Net daily cash = inflows (receipts / sale payments) - outflows (disbursements).
# Schema note: payments.direction ('in' or 'out') is required and signs every
# kind of payment, refunds and reversals included. A pending, failed or cancelled
# payment moved no money; a refunded one did, and its refund is a payment too. The payment time is paid_at (fallback created_at). Today is
# left out: a partial day would end every series on a skewed last input.
SQL = """
WITH flows AS (
    SELECT company_id,
           date_trunc('day', COALESCE(paid_at, created_at)) AS d,
           CASE WHEN direction = 'out' THEN -amount ELSE amount END AS net
    FROM payments
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR company_id = CAST(:company_id AS text))
      AND status IN ('completed', 'refunded')
      AND COALESCE(voided, false) = false
      AND deleted_at IS NULL
      AND COALESCE(paid_at, created_at) < date_trunc('day', now())
)
SELECT company_id::text AS series_id, d AS ds, sum(net) AS y
FROM flows
GROUP BY 1, 2
ORDER BY 1, 2
"""


@register
class CashflowForecast(TimeSeriesForecastTask):
    name: ClassVar[str] = "forecasting.cashflow_forecast"
    domain: ClassVar[str] = "forecasting"
    title: ClassVar[str] = "Cashflow forecast"
    description: ClassVar[str] = "Forecast net daily cash position for treasury planning."
    output_target: ClassVar[str] = "erp.ml_predictions"

    lookback: ClassVar[int] = 30
    horizon: ClassVar[int] = 14
    sql: ClassVar[str] = SQL
    n_series: ClassVar[int] = 4
    length: ClassVar[int] = 300
    # Net cash can be negative; do not clip the horizon sum to ≥0.
    clip_nonnegative: ClassVar[bool] = False
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=12, batch_size=64)
