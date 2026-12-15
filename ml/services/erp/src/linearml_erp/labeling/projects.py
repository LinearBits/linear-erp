"""Label Studio project definitions for the tasks that need human labels.

Vision tasks and a couple of NLP tasks ship with a labeling config so annotators
can produce training data; exports land in ``data/labeled/<task>/``.
"""

from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class LabelingProject:
    task: str
    kind: str  # "image" | "text"
    title: str
    label_config: str


def _image_choices(*labels: str) -> str:
    choices = "\n    ".join(f'<Choice value="{label}"/>' for label in labels)
    return (
        "<View>\n"
        '  <Image name="image" value="$image"/>\n'
        '  <Choices name="label" toName="image">\n'
        f"    {choices}\n"
        "  </Choices>\n"
        "</View>"
    )


def _text_choices(*labels: str) -> str:
    choices = "\n    ".join(f'<Choice value="{label}"/>' for label in labels)
    return (
        "<View>\n"
        '  <Text name="text" value="$text"/>\n'
        '  <Choices name="label" toName="text">\n'
        f"    {choices}\n"
        "  </Choices>\n"
        "</View>"
    )


# The label sets are starting points — edit in Label Studio to fit your catalog.
PROJECTS: list[LabelingProject] = [
    LabelingProject(
        "vision.image_tagging",
        "image",
        "Product image tagging",
        _image_choices("apparel", "electronics", "grocery", "home", "beauty", "other"),
    ),
    LabelingProject(
        "vision.invoice_ocr",
        "image",
        "Invoice / receipt type",
        _image_choices("invoice", "receipt", "other"),
    ),
    LabelingProject(
        "vision.produce_recognition",
        "image",
        "Produce recognition",
        _image_choices("apple", "banana", "tomato", "potato", "onion", "other"),
    ),
    LabelingProject(
        "vision.qc_vision",
        "image",
        "QC defect detection",
        _image_choices("ok", "defect"),
    ),
    LabelingProject(
        "nlp.ticket_triage",
        "text",
        "Support ticket triage",
        _text_choices("billing", "shipping", "returns", "technical", "account", "other"),
    ),
    LabelingProject(
        "nlp.sentiment",
        "text",
        "Sentiment",
        _text_choices("negative", "positive"),
    ),
]


def project_for(task: str) -> LabelingProject | None:
    return next((p for p in PROJECTS if p.task == task), None)
