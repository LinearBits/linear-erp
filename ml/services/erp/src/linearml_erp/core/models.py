"""Keras/TensorFlow model archetype builders.

Every function imports TensorFlow lazily so the rest of the package (registry,
CLI, API metadata) works without the heavy stack installed. These builders are
shared by the task-type base classes in ``task_types.py``.
"""

from __future__ import annotations

from importlib import import_module
from typing import Any

import numpy as np
import pandas as pd

from linearml_erp.core.features.spec import FeatureSpec


def df_to_inputs(df: pd.DataFrame, spec: FeatureSpec) -> dict[str, np.ndarray]:
    """Turn a DataFrame into the named-input dict the tabular models expect."""
    inputs: dict[str, np.ndarray] = {}
    if spec.numeric:
        inputs["numeric"] = (
            df[spec.numeric]
            .apply(pd.to_numeric, errors="coerce")
            .fillna(0.0)
            .to_numpy(dtype="float32")
        )
    for c in spec.categorical:
        inputs[f"cat__{c}"] = df[c].astype(str).to_numpy().reshape(-1)
    for c in spec.text:
        inputs[f"txt__{c}"] = df[c].astype(str).to_numpy().reshape(-1)
    return inputs


def _embedding_dim(cardinality: int) -> int:
    return int(min(50, max(2, round(cardinality**0.5) + 1)))


def build_tabular_dnn(
    spec: FeatureSpec,
    train_inputs: dict[str, np.ndarray],
    objective: str = "binary",
    num_classes: int = 1,
    hidden: tuple[int, ...] = (128, 64),
    learning_rate: float = 1e-3,
) -> Any:
    """Feature-columns DNN for binary/multiclass classification or regression."""
    tf = import_module("tensorflow")

    keras = tf.keras
    layers = keras.layers
    inputs: dict[str, Any] = {}
    encoded: list[Any] = []

    if spec.numeric:
        num_in = layers.Input(shape=(len(spec.numeric),), name="numeric", dtype="float32")
        norm = layers.Normalization()
        norm.adapt(train_inputs["numeric"])
        inputs["numeric"] = num_in
        encoded.append(norm(num_in))

    for c in spec.categorical:
        name = f"cat__{c}"
        ci = layers.Input(shape=(1,), name=name, dtype="string")
        lookup = layers.StringLookup(output_mode="int")
        lookup.adapt(train_inputs[name])
        vocab = lookup.vocabulary_size()
        emb = layers.Embedding(input_dim=vocab, output_dim=_embedding_dim(vocab))
        x = layers.Flatten()(emb(lookup(ci)))
        inputs[name] = ci
        encoded.append(x)

    x = layers.Concatenate()(encoded) if len(encoded) > 1 else encoded[0]
    for units in hidden:
        x = layers.Dense(units, activation="relu")(x)
        x = layers.Dropout(0.2)(x)

    if objective == "regression":
        out = layers.Dense(1, name="output")(x)
        loss, metrics = "mse", ["mae"]
    elif objective == "multiclass":
        out = layers.Dense(num_classes, activation="softmax", name="output")(x)
        loss, metrics = "sparse_categorical_crossentropy", ["accuracy"]
    else:  # binary
        out = layers.Dense(1, activation="sigmoid", name="output")(x)
        loss, metrics = "binary_crossentropy", ["accuracy", keras.metrics.AUC(name="auc")]

    model = keras.Model(inputs=inputs, outputs=out)
    model.compile(optimizer=keras.optimizers.Adam(learning_rate), loss=loss, metrics=metrics)
    return model


def build_autoencoder(n_inputs: int, latent: int = 8, learning_rate: float = 1e-3) -> Any:
    """Symmetric MLP autoencoder for reconstruction-error anomaly detection.

    A ``Normalization`` first layer is included so raw features can be fed in;
    adapt it on training data before ``fit``.
    """
    tf = import_module("tensorflow")

    keras = tf.keras
    layers = keras.layers
    inp = layers.Input(shape=(n_inputs,), dtype="float32")
    norm = layers.Normalization(name="norm")
    x = norm(inp)
    x = layers.Dense(max(32, n_inputs), activation="relu")(x)
    x = layers.Dense(latent, activation="relu", name="latent")(x)
    x = layers.Dense(max(32, n_inputs), activation="relu")(x)
    out = layers.Dense(n_inputs, name="recon")(x)
    model = keras.Model(inp, out)
    model.compile(optimizer=keras.optimizers.Adam(learning_rate), loss="mse")
    return model


def build_lstm_forecaster(
    lookback: int, horizon: int, n_features: int = 1, learning_rate: float = 1e-3
) -> Any:
    """LSTM seq-to-vector forecaster: (lookback, n_features) -> horizon."""
    tf = import_module("tensorflow")

    keras = tf.keras
    layers = keras.layers
    model = keras.Sequential(
        [
            layers.Input(shape=(lookback, n_features)),
            layers.LSTM(64, return_sequences=True),
            layers.LSTM(32),
            layers.Dense(32, activation="relu"),
            layers.Dense(horizon),
        ]
    )
    model.compile(optimizer=keras.optimizers.Adam(learning_rate), loss="mse", metrics=["mae"])
    return model


def build_text_classifier(
    num_classes: int,
    train_texts: np.ndarray,
    vocab_size: int = 20000,
    seq_len: int = 64,
    embed_dim: int = 64,
    learning_rate: float = 1e-3,
) -> Any:
    """TextVectorization -> Embedding -> pooling -> Dense classifier.

    Uses no pretrained weights so it runs fully offline; swap in a KerasNLP /
    TF Hub BERT backbone for production quality.
    """
    tf = import_module("tensorflow")

    keras = tf.keras
    layers = keras.layers
    vectorizer = layers.TextVectorization(max_tokens=vocab_size, output_sequence_length=seq_len)
    vectorizer.adapt(train_texts)
    inp = layers.Input(shape=(1,), dtype="string")
    x = vectorizer(inp)
    x = layers.Embedding(vocab_size + 1, embed_dim, mask_zero=True)(x)
    x = layers.GlobalAveragePooling1D()(x)
    x = layers.Dense(64, activation="relu")(x)
    if num_classes <= 2:
        out = layers.Dense(1, activation="sigmoid")(x)
        loss, metrics = "binary_crossentropy", ["accuracy"]
    else:
        out = layers.Dense(num_classes, activation="softmax")(x)
        loss, metrics = "sparse_categorical_crossentropy", ["accuracy"]
    model = keras.Model(inp, out)
    model.compile(optimizer=keras.optimizers.Adam(learning_rate), loss=loss, metrics=metrics)
    return model


def build_text_embedder(
    train_texts: np.ndarray,
    dim: int = 128,
    vocab_size: int = 20000,
    seq_len: int = 64,
) -> Any:
    """Produce L2-normalized text embeddings (offline USE-style fallback)."""
    tf = import_module("tensorflow")

    keras = tf.keras
    layers = keras.layers
    vectorizer = layers.TextVectorization(max_tokens=vocab_size, output_sequence_length=seq_len)
    vectorizer.adapt(train_texts)
    inp = layers.Input(shape=(1,), dtype="string")
    x = vectorizer(inp)
    x = layers.Embedding(vocab_size + 1, dim, mask_zero=True)(x)
    x = layers.GlobalAveragePooling1D()(x)
    out = layers.UnitNormalization()(x)
    return keras.Model(inp, out)


def build_vision_classifier(
    num_classes: int, img_size: int = 160, learning_rate: float = 1e-3
) -> Any:
    """MobileNetV2 transfer-learning classifier."""
    tf = import_module("tensorflow")

    keras = tf.keras
    layers = keras.layers
    base = keras.applications.MobileNetV2(
        input_shape=(img_size, img_size, 3), include_top=False, weights=None
    )
    base.trainable = False
    inp = layers.Input(shape=(img_size, img_size, 3))
    x = keras.applications.mobilenet_v2.preprocess_input(inp)
    x = base(x, training=False)
    x = layers.GlobalAveragePooling2D()(x)
    x = layers.Dropout(0.2)(x)
    if num_classes <= 2:
        out = layers.Dense(1, activation="sigmoid")(x)
        loss, metrics = "binary_crossentropy", ["accuracy"]
    else:
        out = layers.Dense(num_classes, activation="softmax")(x)
        loss, metrics = "sparse_categorical_crossentropy", ["accuracy"]
    model = keras.Model(inp, out)
    model.compile(optimizer=keras.optimizers.Adam(learning_rate), loss=loss, metrics=metrics)
    return model
