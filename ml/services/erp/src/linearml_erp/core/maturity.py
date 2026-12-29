"""Task maturity tiers for scheduling and HPO.

``MATURE_TASKS`` are SQL-validated tasks (see ``services/erp/tests/test_task_sql.py``).
Nightly Prefect trains these by default; scaffolds remain available via
``train-all --all`` / ``mature_only=False``.

``SCAFFOLD_TASKS`` is the complement of the full ERP catalog (34 - mature).
Keep this list in sync when promoting a scaffold — prefer editing
``MATURE_TASKS`` and regenerating scaffolds from the hub/ERP domain catalog.
"""

from __future__ import annotations

MATURE_TASKS: tuple[str, ...] = (
    # Original top-8
    "forecasting.demand_forecast",
    "forecasting.revenue_forecast",
    "forecasting.cashflow_forecast",
    "customer.churn",
    "customer.ltv",
    "customer.segmentation",
    "recommendations.market_basket",
    "recommendations.personalized_recs",
    # Promoted cohort (CAST binds + schema-safe SQL)
    "customer.lead_scoring",
    "pricing.price_elasticity",
    "ops.delivery_eta",
    "people.attrition",
    "forecasting.stockout_prediction",
    # Promoted December 2026 (live PG18 EXPLAIN verified against erp schema)
    "anomaly.ap_anomaly",
    "anomaly.payment_fraud",
    "anomaly.pos_fraud",
    "anomaly.shrinkage_anomaly",
    "forecasting.staffing_forecast",
    "nlp.auto_categorization",
    "nlp.semantic_search",
    "nlp.sentiment",
    "nlp.ticket_triage",
    "ops.predictive_maintenance",
    "ops.supplier_leadtime",
    "ops.yield_prediction",
    "people.resume_matching",
    "pricing.markdown_optimization",
    "pricing.promo_uplift",
    "recommendations.next_best_offer",
    "recommendations.reorder_timing",
)

# Image-dataset vision tasks (no ERP SQL query; require labeled image corpora).
SCAFFOLD_TASKS: tuple[str, ...] = (
    "vision.image_tagging",
    "vision.invoice_ocr",
    "vision.produce_recognition",
    "vision.qc_vision",
)

# Tabular / DNN-friendly tasks where Optuna over epochs/lr/batch is meaningful.
HPO_TASKS: tuple[str, ...] = (
    "customer.churn",
    "customer.ltv",
    "customer.lead_scoring",
    "pricing.price_elasticity",
    "ops.delivery_eta",
    "people.attrition",
    "forecasting.stockout_prediction",
)
