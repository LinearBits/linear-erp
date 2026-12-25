"""forecasting.staffing_forecast — daily transaction volume to drive staffing."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TimeSeriesForecastTask

# Schema note: sales has no location_id; register_id is the POS-lane proxy
# (fallback company_id), matching revenue_forecast. Today is left out: a
# partial day would end every series on a low last input.
SQL = """
SELECT COALESCE(s.register_id, s.company_id)::text            AS series_id,
       date_trunc('day', COALESCE(s.sale_date, s.created_at)) AS ds,
       count(*)                                               AS y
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
class StaffingForecast(TimeSeriesForecastTask):
    name: ClassVar[str] = "forecasting.staffing_forecast"
    domain: ClassVar[str] = "forecasting"
    title: ClassVar[str] = "Staffing demand forecast"
    description: ClassVar[str] = (
        "Forecast daily transaction volume per location for shift planning."
    )
    output_target: ClassVar[str] = "erp.ml_predictions"

    lookback: ClassVar[int] = 28
    horizon: ClassVar[int] = 7
    sql: ClassVar[str] = SQL
    n_series: ClassVar[int] = 12
    length: ClassVar[int] = 220
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=10, batch_size=128)
