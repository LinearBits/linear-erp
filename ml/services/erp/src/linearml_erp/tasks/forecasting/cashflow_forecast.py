"""forecasting.cashflow_forecast — daily net cash position (LSTM sequence)."""

from __future__ import annotations

from typing import ClassVar

import pandas as pd

from linearml_erp.core.logging import get_logger
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TimeSeriesForecastTask

# Net daily cash = inflows (receipts / sale payments) - outflows (disbursements).
# Schema note: payments.direction ('in' or 'out') is required and signs every
# kind of payment, refunds and reversals included. A pending, failed or cancelled
# payment moved no money; a refunded one did, and its refund is a payment too.
# The payment time is paid_at (fallback created_at). Today is left out: a partial
# day would end every series on a skewed last input.
# Amounts are summed in the company's currency, at the rate recorded on the payment
# when it was posted. The column defaults to 1, so 1 on a payment in another
# currency means none was recorded: the company's own rate table answers then. A
# day holding a payment with no rate at all has no total (NULL).
SQL = """
WITH flows AS (
    SELECT p.company_id,
           date_trunc('day', COALESCE(p.paid_at, p.created_at)) AS d,
           CASE WHEN p.direction = 'out' THEN -p.amount ELSE p.amount END
             * CASE
                 WHEN upper(btrim(p.currency)) IN ('', c.currency) THEN 1
                 WHEN p.exchange_rate > 0 AND p.exchange_rate <> 1 THEN p.exchange_rate
                 ELSE (
                   SELECT CASE WHEN r.to_currency = c.currency THEN r.rate ELSE 1 / r.rate END
                   FROM exchange_rates r
                   WHERE r.tenant_id = p.tenant_id
                     AND r.company_id = p.company_id
                     AND r.deleted_at IS NULL
                     AND NOT r.archived
                     AND ((r.from_currency = upper(btrim(p.currency))
                           AND r.to_currency = c.currency)
                       OR (r.from_currency = c.currency
                           AND r.to_currency = upper(btrim(p.currency))))
                     AND r.effective_date <= COALESCE(p.paid_at, p.created_at)::date
                     AND r.effective_date
                           >= COALESCE(p.paid_at, p.created_at)::date - c.fx_rate_max_age_days
                   ORDER BY r.effective_date DESC, (r.to_currency = c.currency) DESC,
                            r.updated_at DESC
                   LIMIT 1
                 )
               END AS net
    FROM payments p
    JOIN companies c ON c.id = p.company_id AND c.tenant_id = p.tenant_id
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR p.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR p.company_id = CAST(:company_id AS text))
      AND p.status IN ('completed', 'refunded')
      AND COALESCE(p.voided, false) = false
      AND p.deleted_at IS NULL
      AND COALESCE(p.paid_at, p.created_at) < date_trunc('day', now())
)
SELECT company_id::text AS series_id, d AS ds,
       CASE WHEN bool_and(net IS NOT NULL) THEN sum(net) END AS y
FROM flows
GROUP BY 1, 2
ORDER BY 1, 2
"""


NO_RATE = (
    "Cash flow cannot be forecast: some payments are not in the company's currency and have "
    "no exchange rate. Add a recent rate dated on or before each payment under "
    "Finance > Exchange Rates."
)

log = get_logger(__name__)


@register
class CashflowForecast(TimeSeriesForecastTask):
    name: ClassVar[str] = "forecasting.cashflow_forecast"
    domain: ClassVar[str] = "forecasting"
    title: ClassVar[str] = "Cashflow forecast"
    description: ClassVar[str] = "Forecast net daily cash position for treasury planning."
    output_target: ClassVar[str] = "erp.ml_predictions"
    definition_version: ClassVar[int] = 2

    lookback: ClassVar[int] = 30
    horizon: ClassVar[int] = 14
    sql: ClassVar[str] = SQL
    n_series: ClassVar[int] = 4
    length: ClassVar[int] = 300
    # Net cash can be negative; do not clip the horizon sum to ≥0.
    clip_nonnegative: ClassVar[bool] = False
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=12, batch_size=64)

    def _regularize_frame(self, frame: pd.DataFrame) -> pd.DataFrame:
        """Leave out companies with an unconverted day, which would count as zero cash."""
        unconverted = frame.loc[frame[self.value_col].isna(), self.id_col].unique()
        if len(unconverted):
            frame = frame[~frame[self.id_col].isin(unconverted)]
            if frame.empty:
                raise ValueError(NO_RATE)
            log.warning("cashflow.no_exchange_rate", companies=len(unconverted))
        return super()._regularize_frame(frame)
