"""forecasting.demand_forecast — the reference task that locks the template.

LSTM sequence model over daily SKU demand derived from stock movements.
Writes horizon forecasts to the ml schema's ``predictions`` table.
"""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TimeSeriesForecastTask

# Daily units sold per product from stock movements (tenant-scoped).
# Schema note: stock_movements uses moved_at (fallback created_at); sale
# outflows store negative quantity. Net demand is -sum(quantity) so returns
# (positive quantity on a sale row) offset units sold rather than inflating
# abs-volume. Exclude non-sale movement types entirely. Today is left out:
# a partial day would end every series on a low last input.
SQL = """
SELECT sm.product_id::text                                 AS series_id,
       date_trunc('day', COALESCE(sm.moved_at, sm.created_at)) AS ds,
       sum(-sm.quantity)                                   AS y
FROM stock_movements sm
WHERE (CAST(:tenant_id AS uuid) IS NULL OR sm.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR sm.company_id = CAST(:company_id AS text))
  AND sm.movement_type = 'sale'
  AND sm.deleted_at IS NULL
  AND COALESCE(sm.moved_at, sm.created_at) < date_trunc('day', now())
GROUP BY 1, 2
ORDER BY 1, 2
"""


@register
class DemandForecast(TimeSeriesForecastTask):
    name: ClassVar[str] = "forecasting.demand_forecast"
    domain: ClassVar[str] = "forecasting"
    title: ClassVar[str] = "Demand forecast (SKU x day)"
    description: ClassVar[str] = "Forecast per-product daily demand for the next horizon."
    output_target: ClassVar[str] = "erp.ml_predictions"

    id_col: ClassVar[str] = "series_id"
    date_col: ClassVar[str] = "ds"
    value_col: ClassVar[str] = "y"
    lookback: ClassVar[int] = 28
    horizon: ClassVar[int] = 7
    sql: ClassVar[str] = SQL
    n_series: ClassVar[int] = 40
    length: ClassVar[int] = 200
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=8, batch_size=128)
