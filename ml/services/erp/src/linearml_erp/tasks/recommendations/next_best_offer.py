"""recommendations.next_best_offer — promo claim propensity (wide & deep ranking)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import RankingTask

# Schema note: customers has no segment column; customer_category is the proxy
# (aligned with churn / ltv).
SQL = """
WITH claims AS (
    SELECT spc.customer_id,
           spc.promotion_id,
           count(*) AS claim_count,
           max(spc.created_at) AS last_claim_at
    FROM sale_promotion_claims spc
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR spc.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR spc.company_id = CAST(:company_id AS text))
      AND COALESCE(spc.released, false) = false
    GROUP BY spc.customer_id, spc.promotion_id
),
cust_claims AS (
    SELECT customer_id,
           sum(claim_count) AS past_claims,
           max(last_claim_at) AS last_offer_at
    FROM claims
    GROUP BY customer_id
)
SELECT c.id::text                                                   AS customer_id,
       pr.id::text                                                  AS promotion_id,
       COALESCE(c.customer_category, 'unknown')                     AS segment,
       COALESCE(pr.promotion_type, 'unknown')                       AS promo_type,
       COALESCE(pr.applies_to, 'all')                               AS channel,
       COALESCE(pr.discount_value, 0)                               AS discount_pct,
       COALESCE(cc_all.past_claims, 0)                              AS past_claims,
       COALESCE(c.average_order_value, 0)                           AS avg_spend,
       COALESCE(now()::date - cc_all.last_offer_at::date, 999)      AS days_since_last_offer,
       (COALESCE(cc.claim_count, 0) > 0)::int                       AS claimed
FROM customers c
JOIN promotions pr
  ON pr.tenant_id = c.tenant_id
 AND pr.company_id = c.company_id
 AND COALESCE(pr.archived, false) = false
LEFT JOIN claims cc
       ON cc.customer_id = c.id AND cc.promotion_id = pr.id
LEFT JOIN cust_claims cc_all
       ON cc_all.customer_id = c.id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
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
    output_target: ClassVar[str] = "ai_predictions"

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=12, batch_size=512)
