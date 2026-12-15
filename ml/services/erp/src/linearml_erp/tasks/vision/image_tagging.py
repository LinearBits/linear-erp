"""vision.image_tagging — tag product images (MobileNetV2 transfer)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import VisionClassifierTask


@register
class ImageTagging(VisionClassifierTask):
    name: ClassVar[str] = "vision.image_tagging"
    domain: ClassVar[str] = "vision"
    title: ClassVar[str] = "Product image tagging"
    description: ClassVar[str] = "Auto-tag product images with visual attributes."
    output_target: ClassVar[str] = "products.attributes"

    img_size: ClassVar[int] = 160
    num_classes: ClassVar[int] = 10
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=5, batch_size=32)
