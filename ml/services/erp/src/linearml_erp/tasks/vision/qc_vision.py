"""vision.qc_vision — visual quality-control defect detection (CNN)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import VisionClassifierTask


@register
class QCVision(VisionClassifierTask):
    name: ClassVar[str] = "vision.qc_vision"
    domain: ClassVar[str] = "vision"
    title: ClassVar[str] = "Quality-control vision"
    description: ClassVar[str] = "Detect visual defects on the production line (defect vs OK)."
    output_target: ClassVar[str] = "quality_defects"

    img_size: ClassVar[int] = 224
    num_classes: ClassVar[int] = 2
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=6, batch_size=16)
