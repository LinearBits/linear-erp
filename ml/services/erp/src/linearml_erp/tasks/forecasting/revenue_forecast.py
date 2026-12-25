"""forecasting.revenue_forecast — daily revenue per location (LSTM)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TimeSeriesForecastTask

# Schema note: sales has no location_id; register_id is the POS-lane proxy
# (fallback company_id). Revenue is total; the sale time is sale_date.
# Today is left out: a partial day would end every series on a low last input.
SQL = """
SELECT COALESCE(s.register_id, s.company_id)::text           AS series_id,
       date_trunc('day', COALESCE(s.sale_date, s.created_at)) AS ds,
       sum(s.total)                                          AS y
FROM sales s
WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
  AND s.status = 'completed'
  AND COALESCE(s.voided, false) = false
  AND s.deleted_at IS NULL
  AND COALESCE(s.sale_date, s.created_at) < date_trunc('day', now())
GROUP BY 1, 2
ORDER BY 1, 2
"""


@register
class RevenueForecast(TimeSeriesForecastTask):
    name: ClassVar[str] = "forecasting.revenue_forecast"
    domain: ClassVar[str] = "forecasting"
    title: ClassVar[str] = "Revenue forecast (location x day)"
    description: ClassVar[str] = "Forecast daily revenue per location for the next horizon."
    output_target: ClassVar[str] = "erp.ml_predictions"

    lookback: ClassVar[int] = 30
    horizon: ClassVar[int] = 14
    sql: ClassVar[str] = SQL
    n_series: ClassVar[int] = 12
    length: ClassVar[int] = 240
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=10, batch_size=128)
