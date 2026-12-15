"""vision.invoice_ocr — document classification stage of invoice OCR.

This task classifies the document type (invoice / receipt / other) as the first
stage; full text extraction (CNN+CRNN / doc model) runs downstream and drafts
``expenses`` / ``purchase_orders``. Ships needing labeled data (Label Studio).
"""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import VisionClassifierTask


@register
class InvoiceOCR(VisionClassifierTask):
    name: ClassVar[str] = "vision.invoice_ocr"
    domain: ClassVar[str] = "vision"
    title: ClassVar[str] = "Invoice / receipt OCR"
    description: ClassVar[str] = "Classify document type; extract fields to draft expenses/POs."
    output_target: ClassVar[str] = "expenses"

    img_size: ClassVar[int] = 224
    num_classes: ClassVar[int] = 3
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=5, batch_size=16)
