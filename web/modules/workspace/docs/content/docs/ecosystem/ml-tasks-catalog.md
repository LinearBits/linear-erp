---
sidebar_position: 6
---

# ML Tasks Catalog (34 Tasks)

`linearml-erp` registers **34 prediction tasks** across **9 domains**: **30 mature tasks** (whose SQL is continuously verified against the ERP schema and trained by `train-all` and nightly Prefect flows) and **4 scaffold vision tasks** requiring labeled image corpora.

| Domain | Task | Predicts | Tier |
| --- | --- | --- | --- |
| `anomaly` | `ap_anomaly` | Unusual payables and expenses | Mature |
| `anomaly` | `payment_fraud` | Fraudulent payments | Mature |
| `anomaly` | `pos_fraud` | Unusual cashier sessions | Mature |
| `anomaly` | `shrinkage_anomaly` | Unusual stock losses | Mature |
| `customer` | `churn` | Whether a customer stops buying | Mature |
| `customer` | `lead_scoring` | Whether a lead converts | Mature |
| `customer` | `ltv` | Customer lifetime value | Mature |
| `customer` | `segmentation` | Customer groups by buying pattern | Mature |
| `forecasting` | `cashflow_forecast` | Daily net cash position | Mature |
| `forecasting` | `demand_forecast` | Demand for a product | Mature |
| `forecasting` | `revenue_forecast` | Daily revenue per location | Mature |
| `forecasting` | `staffing_forecast` | Daily transaction volume to plan staff | Mature |
| `forecasting` | `stockout_prediction` | Whether a product runs out soon | Mature |
| `nlp` | `auto_categorization` | Category from free text | Mature |
| `nlp` | `semantic_search` | Product embeddings for similarity search | Mature |
| `nlp` | `sentiment` | Customer feedback sentiment | Mature |
| `nlp` | `ticket_triage` | Queue assignment for a support ticket | Mature |
| `ops` | `delivery_eta` | Delivery time in minutes | Mature |
| `ops` | `predictive_maintenance` | Asset failure within a period | Mature |
| `ops` | `supplier_leadtime` | Purchase order lead time in days | Mature |
| `ops` | `yield_prediction` | Manufacturing yield per work order | Mature |
| `people` | `attrition` | Employee attrition risk | Mature |
| `people` | `resume_matching` | Candidate and job matches | Mature |
| `pricing` | `markdown_optimization` | Sell-through against markdown | Mature |
| `pricing` | `price_elasticity` | Demand against price | Mature |
| `pricing` | `promo_uplift` | Extra sales from a promotion | Mature |
| `recommendations` | `market_basket` | Products bought together | Mature |
| `recommendations` | `next_best_offer` | Whether a customer takes an offer | Mature |
| `recommendations` | `personalized_recs` | Products for a customer | Mature |
| `recommendations` | `reorder_timing` | Days until a customer's next order | Mature |
| `vision` | `image_tagging` | Tags for product photos | Scaffold (Vision) |
| `vision` | `invoice_ocr` | Type of a scanned document | Scaffold (Vision) |
| `vision` | `produce_recognition` | Produce recognition at the till | Scaffold (Vision) |
| `vision` | `qc_vision` | Visual defect inspection | Scaffold (Vision) |

Supported classical estimators (`--estimator`) include `classification.*`, `regression.*`, `clustering.*`, `anomaly.*`, and `forecast.*` (plus `auto` model selection and TensorFlow `--extra tf` neural models).
