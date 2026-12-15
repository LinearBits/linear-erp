"""vision.produce_recognition — recognize produce at POS (+ on-device export).

Exports a TensorFlow.js bundle (``export_tfjs``) or a ``.tflite`` model
(``export_tflite``, inherited from :class:`VisionClassifierTask`) so the POS PWA
can run recognition on-device. Ships needing labeled data (Label Studio).
"""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import VisionClassifierTask


@register
class ProduceRecognition(VisionClassifierTask):
    name: ClassVar[str] = "vision.produce_recognition"
    domain: ClassVar[str] = "vision"
    title: ClassVar[str] = "Produce recognition (POS)"
    description: ClassVar[str] = "Recognize produce items at POS; exports TF.js / TFLite."
    output_target: ClassVar[str] = "pos_suggestion_api"

    img_size: ClassVar[int] = 160
    num_classes: ClassVar[int] = 12
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=5, batch_size=32)
