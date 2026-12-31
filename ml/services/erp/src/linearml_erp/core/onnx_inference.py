"""Optional ONNX Runtime, FastEmbed, and LightGBM capability helpers."""

from __future__ import annotations

from dataclasses import dataclass
from importlib.util import find_spec
from pathlib import Path
from typing import Any


@dataclass(frozen=True)
class InferenceCapabilities:
    """Reports which optional CPU inference libraries are installed."""

    onnxruntime: bool
    fastembed: bool
    lightgbm: bool


def inference_capabilities() -> InferenceCapabilities:
    """Probe optional ONNX Runtime, FastEmbed, and LightGBM availability."""
    return InferenceCapabilities(
        onnxruntime=find_spec("onnxruntime") is not None,
        fastembed=find_spec("fastembed") is not None,
        lightgbm=find_spec("lightgbm") is not None,
    )


def load_onnx_session(model_path: Path, *, providers: list[str] | None = None) -> Any:
    """Open an ONNX Runtime inference session on CPU (or caller-provided EPs)."""
    path = Path(model_path)
    if not path.is_file():
        raise FileNotFoundError(f"ONNX model not found: {path}")
    try:
        import onnxruntime as ort
    except ImportError as exc:
        raise RuntimeError(
            "ONNX Runtime is not installed. "
            "Install with: uv sync --package linearml-erp --extra inference"
        ) from exc
    return ort.InferenceSession(str(path), providers=providers or ["CPUExecutionProvider"])


def embed_texts_fastembed(
    texts: list[str],
    *,
    model_name: str = "BAAI/bge-small-en-v1.5",
) -> list[list[float]]:
    """Compute normalized CPU embeddings via FastEmbed (ONNX-backed, Apache-2.0)."""
    if not texts:
        return []
    try:
        from fastembed import TextEmbedding
    except ImportError as exc:
        raise RuntimeError(
            "FastEmbed is not installed. "
            "Install with: uv sync --package linearml-erp --extra inference"
        ) from exc
    embedder = TextEmbedding(model_name=model_name)
    return [vec.tolist() for vec in embedder.embed(texts)]
