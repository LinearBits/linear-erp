"""recommendations.market_basket — basket -> product retrieval (TFRS two-tower).

Training pairs come from completed sales (sale_id as basket). There is no
separate ``carts`` table in the ERP schema today, so baskets are completed
checkouts — cold-start / in-progress carts are not observed.

``score_mode`` (on fit metrics / model mode):
- ``tfrs`` — two-tower retrieval for baskets seen at train time
- ``popularity`` — global top-sellers fallback (also used for unknown basket_id)

Unknown ``basket_id`` values at predict time always fall back to popularity.
"""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import RetrievalTask

# Prefer a carts table when one exists; until then, completed sales are the
# only basket identity available (cold-start carts score via popularity).
SQL = """
SELECT s.id::text          AS basket_id,
       si.product_id::text AS product_id
FROM sale_items si
JOIN sales s
  ON s.id = si.sale_id
 AND s.tenant_id = si.tenant_id
 AND s.company_id = si.company_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
  AND s.status = 'completed'
  AND COALESCE(s.voided, false) = false
  AND s.deleted_at IS NULL
  AND si.deleted_at IS NULL
  AND si.product_id IS NOT NULL
"""


@register
class MarketBasket(RetrievalTask):
    name: ClassVar[str] = "recommendations.market_basket"
    domain: ClassVar[str] = "recommendations"
    title: ClassVar[str] = "Market basket recommendations"
    description: ClassVar[str] = (
        "Frequently-bought-together via a two-tower retrieval model "
        "(popularity fallback for unknown baskets / cold-start)."
    )
    output_target: ClassVar[str] = "erp.ml_recommendations"

    user_col: ClassVar[str] = "basket_id"
    item_col: ClassVar[str] = "product_id"
    top_k: ClassVar[int] = 10
    sql: ClassVar[str] = SQL
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=6, batch_size=1024)
