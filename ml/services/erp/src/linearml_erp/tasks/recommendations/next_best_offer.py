"""recommendations.next_best_offer — promo claim propensity (wide & deep ranking)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import RankingTask

# Schema note: customers has no segment column; customer_category is the proxy
# (aligned with churn / ltv). Historical features are computed strictly before
# COALESCE(pr.starts_at, pr.created_at) and exclude the target promotion claim.
# Negative sampling is bounded to at most 10 unclaimed promotions per customer.
SQL = """
WITH positives AS (
    SELECT DISTINCT spc.tenant_id,
                    spc.company_id,
                    spc.customer_id,
                    spc.promotion_id,
                    1 AS claimed
    FROM sale_promotion_claims spc
    JOIN customers c
      ON c.id = spc.customer_id
     AND c.tenant_id = spc.tenant_id
     AND c.company_id = spc.company_id
     AND c.deleted_at IS NULL
    JOIN promotions pr
      ON pr.id = spc.promotion_id
     AND pr.tenant_id = spc.tenant_id
     AND pr.company_id = spc.company_id
     AND COALESCE(pr.archived, false) = false
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR spc.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR spc.company_id = CAST(:company_id AS text))
      AND COALESCE(spc.released, false) = false
),
negatives AS (
    SELECT c.tenant_id,
           c.company_id,
           c.id AS customer_id,
           neg.id AS promotion_id,
           0 AS claimed
    FROM customers c
    JOIN LATERAL (
        SELECT pr.id
        FROM promotions pr
        WHERE pr.tenant_id = c.tenant_id
          AND pr.company_id = c.company_id
          AND COALESCE(pr.archived, false) = false
          AND NOT EXISTS (
              SELECT 1
              FROM sale_promotion_claims spc_ex
              WHERE spc_ex.tenant_id = c.tenant_id
                AND spc_ex.company_id = c.company_id
                AND spc_ex.customer_id = c.id
                AND spc_ex.promotion_id = pr.id
                AND COALESCE(spc_ex.released, false) = false
          )
        ORDER BY md5(c.id || ':' || pr.id)
        LIMIT 10
    ) neg ON true
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
      AND c.deleted_at IS NULL
),
pairs AS (
    SELECT tenant_id, company_id, customer_id, promotion_id, claimed FROM positives
    UNION ALL
    SELECT tenant_id, company_id, customer_id, promotion_id, claimed FROM negatives
)
SELECT pairs.customer_id::text                                      AS customer_id,
       pairs.promotion_id::text                                     AS promotion_id,
       COALESCE(c.customer_category, 'unknown')                     AS segment,
       COALESCE(pr.promotion_type, 'unknown')                       AS promo_type,
       COALESCE(pr.applies_to, 'all')                               AS channel,
       CASE WHEN pr.promotion_type IN ('percentage', 'percentage_off')
            THEN COALESCE(pr.discount_value, 0)
            ELSE 0 END                                              AS discount_pct,
       COALESCE(hist.past_claims, 0)                                AS past_claims,
       COALESCE(sales_hist.avg_spend, 0)                            AS avg_spend,
       COALESCE(
           GREATEST(0, COALESCE(pr.starts_at, pr.created_at)::date - hist.last_offer_at::date),
           999
       )                                                            AS days_since_last_offer,
       pairs.claimed                                                AS claimed
FROM pairs
JOIN customers c
  ON c.id = pairs.customer_id
 AND c.tenant_id = pairs.tenant_id
 AND c.company_id = pairs.company_id
 AND c.deleted_at IS NULL
JOIN promotions pr
  ON pr.id = pairs.promotion_id
 AND pr.tenant_id = pairs.tenant_id
 AND pr.company_id = pairs.company_id
LEFT JOIN LATERAL (
    SELECT count(*) AS past_claims,
           max(spc2.created_at) AS last_offer_at
    FROM sale_promotion_claims spc2
    WHERE spc2.tenant_id = pairs.tenant_id
      AND spc2.company_id = pairs.company_id
      AND spc2.customer_id = pairs.customer_id
      AND spc2.promotion_id <> pairs.promotion_id
      AND COALESCE(spc2.released, false) = false
      AND spc2.created_at < COALESCE(pr.starts_at, pr.created_at)
      AND (CAST(:tenant_id AS uuid) IS NULL OR spc2.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR spc2.company_id = CAST(:company_id AS text))
) hist ON true
LEFT JOIN LATERAL (
    SELECT avg(s.total) AS avg_spend
    FROM sales s
    WHERE s.tenant_id = pairs.tenant_id
      AND s.company_id = pairs.company_id
      AND s.customer_id = pairs.customer_id
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
      AND COALESCE(s.sale_date, s.created_at) < COALESCE(pr.starts_at, pr.created_at)
      AND (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
) sales_hist ON true
WHERE (CAST(:tenant_id AS uuid) IS NULL OR pairs.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR pairs.company_id = CAST(:company_id AS text))
"""

SPEC = FeatureSpec(
    id_cols=["customer_id", "promotion_id"],
    numeric=["discount_pct", "past_claims", "avg_spend", "days_since_last_offer"],
    categorical=["segment", "promo_type", "channel"],
    label="claimed",
    cardinality={"segment": 5, "promo_type": 6, "channel": 4},
)


@register
class NextBestOffer(RankingTask):
    name: ClassVar[str] = "recommendations.next_best_offer"
    domain: ClassVar[str] = "recommendations"
    title: ClassVar[str] = "Next best offer"
    description: ClassVar[str] = "Rank promotions per customer by claim propensity."
    output_target: ClassVar[str] = "erp.ml_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=12, batch_size=512)
