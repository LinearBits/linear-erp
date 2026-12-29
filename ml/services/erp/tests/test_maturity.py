from linearml_erp.core.maturity import HPO_TASKS, MATURE_TASKS, SCAFFOLD_TASKS
from linearml_erp.core.registry_tasks import all_tasks


def test_mature_tasks_are_registered() -> None:
    registry = all_tasks()
    missing = [name for name in MATURE_TASKS if name not in registry]
    assert not missing


def test_scaffold_tasks_are_registered() -> None:
    registry = all_tasks()
    missing = [name for name in SCAFFOLD_TASKS if name not in registry]
    assert not missing


def test_hpo_tasks_are_registered() -> None:
    registry = all_tasks()
    missing = [name for name in HPO_TASKS if name not in registry]
    assert not missing


def test_mature_includes_promoted_cohort() -> None:
    promoted = {
        "customer.lead_scoring",
        "pricing.price_elasticity",
        "ops.delivery_eta",
        "people.attrition",
        "forecasting.stockout_prediction",
    }
    assert promoted <= set(MATURE_TASKS)
    assert len(MATURE_TASKS) >= 13


def test_mature_and_scaffold_partition_registry() -> None:
    registry = set(all_tasks())
    mature = set(MATURE_TASKS)
    scaffolds = set(SCAFFOLD_TASKS)
    assert not (mature & scaffolds)
    assert mature | scaffolds == registry
    assert len(mature) == 30
    assert scaffolds == {
        "vision.image_tagging",
        "vision.invoice_ocr",
        "vision.produce_recognition",
        "vision.qc_vision",
    }


def test_hpo_tasks_have_fail_closed_acceptance_policies() -> None:
    registry = all_tasks()
    for name in HPO_TASKS:
        cfg = registry[name]().config()
        assert cfg.acceptance_min_metrics or cfg.acceptance_max_metrics, name
        assert cfg.promotion_metric, name
        assert cfg.promotion_require_acceptance is True, name
        assert cfg.promotion_require_test is True, name


def test_all_mature_tasks_have_acceptance_and_incumbent_gates() -> None:
    registry = all_tasks()
    for name in MATURE_TASKS:
        cfg = registry[name]().config()
        assert cfg.acceptance_min_metrics or cfg.acceptance_max_metrics, name
        assert cfg.promotion_metric, name
        assert cfg.promotion_require_acceptance is True, name
