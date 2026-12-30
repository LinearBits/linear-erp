"""people.attrition — employee attrition risk (classifier)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
WITH att AS (
    SELECT a.employee_id,
           avg(EXTRACT(EPOCH FROM (a.clock_out - a.clock_in)) / 3600.0)
               FILTER (
                   WHERE a.clock_in IS NOT NULL
                     AND a.clock_out IS NOT NULL
                     AND a.clock_out >= a.clock_in
               )
               AS avg_hours,
           count(*) FILTER (WHERE a.status = 'absent') AS absence_days
    FROM attendance a
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR a.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR a.company_id = CAST(:company_id AS text))
      AND a.deleted_at IS NULL
    GROUP BY a.employee_id
),
reviews AS (
    SELECT pr.employee_id,
           avg(pr.overall_score) AS avg_rating,
           max(pr.review_date) AS last_review_date
    FROM performance_reviews pr
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR pr.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR pr.company_id = CAST(:company_id AS text))
      AND COALESCE(pr.archived, false) = false
      AND COALESCE(pr.voided, false) = false
    GROUP BY pr.employee_id
)
SELECT e.id::text                                                         AS employee_id,
       COALESCE(d.name, e.department_id, 'unknown')                       AS department,
       COALESCE(e.job_title, e.pos_role, 'unknown')                       AS role,
       (now()::date - COALESCE(e.hire_date, e.created_at::date))          AS tenure_days,
       COALESCE(e.salary, 0)                                              AS salary,
       COALESCE(a.avg_hours, 0)                                           AS avg_hours,
       COALESCE(a.absence_days, 0)                                        AS absence_days,
       COALESCE(pr.avg_rating, 3)                                         AS satisfaction,
       (now()::date - COALESCE(pr.last_review_date, e.hire_date, e.created_at::date))
           AS last_promo_days,
       (e.termination_date IS NOT NULL
        OR e.employment_status IN ('terminated', 'resigned', 'inactive'))::int AS attrited
FROM employees e
LEFT JOIN departments d
       ON d.id = e.department_id
      AND d.tenant_id = e.tenant_id
      AND d.company_id = e.company_id
      AND d.deleted_at IS NULL
LEFT JOIN att a ON a.employee_id = e.id
LEFT JOIN reviews pr ON pr.employee_id = e.id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR e.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR e.company_id = CAST(:company_id AS text))
  AND e.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["employee_id"],
    numeric=[
        "tenure_days",
        "salary",
        "avg_hours",
        "absence_days",
        "satisfaction",
        "last_promo_days",
    ],
    categorical=["department", "role"],
    label="attrited",
    cardinality={"department": 8, "role": 12},
)


@register
class Attrition(TabularSupervisedTask):
    name: ClassVar[str] = "people.attrition"
    domain: ClassVar[str] = "people"
    title: ClassVar[str] = "Employee attrition"
    description: ClassVar[str] = "Predict which employees are at risk of leaving."
    output_target: ClassVar[str] = "ai_predictions"

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=18, batch_size=128)
