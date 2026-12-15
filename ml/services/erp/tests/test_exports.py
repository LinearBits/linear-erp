"""On-device export (TFLite) from a vision task (skipped without TensorFlow).

Uses a tiny standalone model so the conversion path is exercised without
downloading MobileNet ImageNet weights (keeps the test offline/fast).
"""

from __future__ import annotations

import pytest

pytest.importorskip("tensorflow")

import tensorflow as tf

from linearml_erp.core import registry
from linearml_erp.core.registry_tasks import get_task


def _tiny_saved(task_name: str) -> None:
    task = get_task(task_name)
    model = tf.keras.Sequential(
        [tf.keras.layers.Input((4,)), tf.keras.layers.Dense(3, activation="softmax")]
    )
    version_dir = registry.new_version_dir(task.name)
    registry.write_metadata(version_dir, {"production_eligible": True})
    task.save_model(model, version_dir)
    registry.set_latest(task.name, version_dir)


def test_export_tflite_writes_file() -> None:
    _tiny_saved("vision.image_tagging")
    out = get_task("vision.image_tagging").export_tflite()
    assert out.exists()
    assert out.stat().st_size > 0
    assert out.suffix == ".tflite"


def test_export_tfjs_when_available() -> None:
    pytest.importorskip("tensorflowjs")  # optional dep (tf extra)
    _tiny_saved("vision.produce_recognition")
    out = get_task("vision.produce_recognition").export_tfjs()
    assert out.exists()
