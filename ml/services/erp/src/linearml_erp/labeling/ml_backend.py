"""Label Studio ML Backend — model-assisted pre-labeling.

Wraps a trained ``linear-ml`` text task (e.g. ``nlp.sentiment``,
``nlp.ticket_triage``) as a Label Studio ML backend so annotators see model
predictions to accept/correct, dramatically speeding up labeling.

Run it from the ML workspace root::

    LINEAR_ML_LS_TASK=nlp.sentiment \\
        uv run --project tooling/labeling python -m linearml_erp.labeling.wsgi

then connect the backend URL in the Label Studio project settings.

The ``label_studio_ml`` package is optional; this module imports cleanly
without it (using a small shim) so the rest of the CLI is unaffected.
"""

from __future__ import annotations

import math
import os
from typing import Any, ClassVar

from linearml_erp.core.logging import get_logger
from linearml_erp.core.registry_tasks import get_task
from linearml_erp.core.serving import get_predictor

log = get_logger(__name__)

try:  # optional dependency (isolated labeling runtime)
    from label_studio_ml.model import LabelStudioMLBase

    _HAS_LS_ML = True
except Exception:  # pragma: no cover - optional dep

    class LabelStudioMLBase:  # type: ignore[no-redef]
        """Minimal shim so the module imports without label-studio-ml."""

        parsed_label_config: ClassVar[dict[str, Any]] = {}

        def __init__(self, **kwargs: Any) -> None:
            self._kwargs = kwargs

    _HAS_LS_ML = False


class LinearMLBackend(LabelStudioMLBase):
    """Pre-labels text-classification projects using a trained linear-ml task."""

    def __init__(self, task_name: str | None = None, **kwargs: Any) -> None:
        super().__init__(**kwargs)
        self.task_name = task_name or os.getenv("LINEAR_ML_LS_TASK") or "nlp.sentiment"
        self.predictor = get_predictor()

    def _control(self) -> tuple[str, str, list[str]]:
        """Return (from_name, to_name, labels) for the first Choices control."""
        if _HAS_LS_ML and not getattr(self, "label_config", None):
            return "label", "text", []
        cfg = getattr(self, "parsed_label_config", {}) or {}
        for from_name, info in cfg.items():
            to_names = info.get("to_name") or ["text"]
            labels = list(info.get("labels", []))
            class_labels = getattr(get_task(self.task_name), "class_labels", ())
            if labels and class_labels:
                matches = [
                    [label for label in labels if label.casefold() == name.casefold()]
                    for name in class_labels
                ]
                if all(len(match) == 1 for match in matches):
                    labels = [match[0] for match in matches]
                elif any(matches):
                    raise ValueError(
                        "Label Studio choices must contain each model class exactly once "
                        "or use entirely custom labels in model class order"
                    )
            return from_name, to_names[0], labels
        return "label", "text", []

    def _records(self, tasks: list[dict[str, Any]], to_name: str) -> list[dict[str, Any]]:
        if not tasks:
            return []
        from linearml_erp.core.task_types import TextClassifierTask

        task = get_task(self.task_name)
        spec = getattr(task, "spec", None)
        id_cols = spec.id_cols if spec is not None else []
        can_use_row_id = isinstance(task, TextClassifierTask) and len(id_cols) == 1
        records = []
        for index, item in enumerate(tasks):
            data = item.get("data", {})
            record = {**data, "text": data.get(to_name) or _first_value(data)}
            for column in id_cols:
                if column in record:
                    if record[column] is None:
                        raise ValueError(f"Task data identity '{column}' must not be null")
                    continue
                if not can_use_row_id or (spec is not None and column in spec.all_features()):
                    raise ValueError(f"Missing task data identity '{column}' for {self.task_name}")
                record[column] = (
                    item["id"] if item.get("id") is not None else f"label-studio-row-{index}"
                )
            records.append(record)
        return records

    def predict(self, tasks: list[dict[str, Any]], **kwargs: Any) -> list[dict[str, Any]]:
        from_name, to_name, labels = self._control()
        records = self._records(tasks, to_name)
        try:
            preds = self.predictor.predict_records(self.task_name, records)
        except Exception as exc:
            log.warning("ls_backend.predict_failed", task=self.task_name, error=str(exc))
            return []

        results: list[dict[str, Any]] = []
        for p in preds:
            try:
                idx = int(p.get("prediction", 0) or 0)
            except (TypeError, ValueError):
                log.warning("ls_backend.invalid_prediction_index", task=self.task_name)
                continue
            choice = labels[idx] if 0 <= idx < len(labels) else str(idx)
            confidence, positive = _number(p.get("confidence")), _number(p.get("score"))
            if confidence is not None:
                score = confidence
            elif positive is not None:
                # A binary classifier scores P(positive): the confidence in a
                # negative pre-label is its complement.
                score = 1.0 - positive if idx == 0 else positive
            else:
                # No score at all: no confidence to report.
                score = 0.0
            results.append(
                {
                    "result": [
                        {
                            "from_name": from_name,
                            "to_name": to_name,
                            "type": "choices",
                            "value": {"choices": [choice]},
                        }
                    ],
                    "score": score,
                    "model_version": self.task_name,
                }
            )
        return results


def _number(value: Any) -> float | None:
    """value as a float, or None when it is missing or NaN."""
    if value is None:
        return None
    try:
        number = float(value)
    except (TypeError, ValueError):
        return None
    return None if not math.isfinite(number) else number


def _first_value(data: dict[str, Any]) -> str:
    for v in data.values():
        if isinstance(v, str):
            return v
    return ""


def create_backend(task_name: str | None = None) -> LinearMLBackend:
    """Factory used by ``label-studio-ml start`` (or tests)."""
    return LinearMLBackend(task_name=task_name)
