"""The registry must discover all 34 tasks with consistent metadata."""

from __future__ import annotations

from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.registry_tasks import all_tasks, by_domain, get_task

EXPECTED_DOMAINS = {
    "forecasting",
    "customer",
    "anomaly",
    "nlp",
    "recommendations",
    "pricing",
    "ops",
    "people",
    "vision",
}


def test_thirty_four_tasks() -> None:
    assert len(all_tasks()) == 34


def test_all_domains_present() -> None:
    assert set(by_domain()) == EXPECTED_DOMAINS


def test_task_metadata_consistent() -> None:
    for name, cls in all_tasks().items():
        assert cls.name == name
        assert cls.domain in EXPECTED_DOMAINS
        assert cls.output_target
        inst = get_task(name)
        assert isinstance(inst, BaseTask)
        info = inst.info()
        assert info["name"] == name


def test_names_are_domain_prefixed() -> None:
    for name, cls in all_tasks().items():
        assert name.startswith(f"{cls.domain}.")
