"""ops.supplier_leadtime — predict PO lead time in days (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
WITH po_lines AS (
    SELECT poi.tenant_id,
           poi.company_id,
           poi.purchase_order_id,
           sum(poi.quantity) AS total_quantity,
           count(*) AS num_line_items,
           min(p.category_id) AS product_category
    FROM purchase_order_items poi
    LEFT JOIN products p
           ON p.id = poi.product_id
          AND p.tenant_id = poi.tenant_id
          AND p.company_id = poi.company_id
          AND p.deleted_at IS NULL
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR poi.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR poi.company_id = CAST(:company_id AS text))
      AND poi.deleted_at IS NULL
    GROUP BY poi.tenant_id, poi.company_id, poi.purchase_order_id
)
SELECT po.id::text                                                                      AS po_id,
       COALESCE(po.supplier_id, 'unknown')::text AS supplier_id,
       COALESCE(pl.product_category, 'unknown')::text AS product_category,
       COALESCE(pl.total_quantity, 0) AS order_qty,
       COALESCE(sh.avg_lead_time_days, 7) AS supplier_avg_leadtime,
       COALESCE(NULLIF(po.raw_payload->>'distance_km', '')::double precision, 0) AS distance_km,
       COALESCE(pl.num_line_items, 0) AS num_line_items,
       (COALESCE(gr.received_at, gr.receipt_date)::date
        - COALESCE(po.issued_at, po.created_at)::date) AS lead_time_days
FROM purchase_orders po
JOIN goods_receipts gr
  ON gr.purchase_order_id = po.id
 AND gr.tenant_id = po.tenant_id
 AND gr.company_id = po.company_id
 AND gr.deleted_at IS NULL
LEFT JOIN po_lines pl
       ON pl.purchase_order_id = po.id
      AND pl.tenant_id = po.tenant_id
      AND pl.company_id = po.company_id
LEFT JOIN LATERAL (
    SELECT avg((COALESCE(gr2.received_at, gr2.receipt_date)::date
                - COALESCE(po2.issued_at, po2.created_at)::date)::double precision)
               AS avg_lead_time_days
    FROM purchase_orders po2
    JOIN goods_receipts gr2
      ON gr2.purchase_order_id = po2.id
     AND gr2.tenant_id = po2.tenant_id
     AND gr2.company_id = po2.company_id
     AND gr2.deleted_at IS NULL
    WHERE po2.tenant_id = po.tenant_id
      AND po2.company_id = po.company_id
      AND po2.supplier_id = po.supplier_id
      AND po2.id <> po.id
      AND po2.deleted_at IS NULL
      AND COALESCE(po2.voided, false) = false
      AND COALESCE(gr2.received_at, gr2.receipt_date) IS NOT NULL
      AND COALESCE(gr2.received_at, gr2.receipt_date) < COALESCE(po.issued_at, po.created_at)
      AND (CAST(:tenant_id AS uuid) IS NULL OR po2.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR po2.company_id = CAST(:company_id AS text))
) sh ON true
WHERE (CAST(:tenant_id AS uuid) IS NULL OR po.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR po.company_id = CAST(:company_id AS text))
  AND po.deleted_at IS NULL
  AND COALESCE(po.voided, false) = false
  AND COALESCE(gr.received_at, gr.receipt_date) IS NOT NULL
"""

SPEC = FeatureSpec(
    id_cols=["po_id"],
    numeric=["order_qty", "supplier_avg_leadtime", "distance_km", "num_line_items"],
    categorical=["supplier_id", "product_category"],
    label="lead_time_days",
    cardinality={"supplier_id": 20, "product_category": 15},
)


@register
class SupplierLeadtime(TabularSupervisedTask):
    name: ClassVar[str] = "ops.supplier_leadtime"
    domain: ClassVar[str] = "ops"
    title: ClassVar[str] = "Supplier lead time"
    description: ClassVar[str] = "Predict purchase-order lead time for better planning."
    output_target: ClassVar[str] = "erp.ml_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=18, batch_size=256)
