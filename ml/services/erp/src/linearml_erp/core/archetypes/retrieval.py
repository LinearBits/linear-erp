"""Retrieval model archetype (TFRS two-tower with popularity fallback)."""

from __future__ import annotations

import json
from importlib import import_module
from pathlib import Path
from typing import Any, ClassVar

import numpy as np
import pandas as pd

from linearml_erp.core.base_task import BaseTask
from linearml_erp.core.data_access import load_interactions_or_synthesize
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.schemas import Dataset, Predictions, TaskConfig
from linearml_erp.core.tenancy import TenantCtx


class RetrievalTask(BaseTask):
    user_col: ClassVar[str] = "user_id"
    item_col: ClassVar[str] = "item_id"
    top_k: ClassVar[int] = 10
    embed_dim: ClassVar[int] = 32
    sql: ClassVar[str] = ""
    n_users: ClassVar[int] = 400
    n_items: ClassVar[int] = 200
    n_events: ClassVar[int] = 8000

    def prepare_data(self, ctx: TenantCtx) -> Dataset:
        frame = load_interactions_or_synthesize(
            sql=self.sql,
            ctx=ctx,
            user_col=self.user_col,
            item_col=self.item_col,
            n_users=self.n_users,
            n_items=self.n_items,
            n_events=self.n_events,
        )
        spec = FeatureSpec(id_cols=[self.user_col])
        return Dataset(frame=frame, spec=spec, kind="interactions")

    def build_model(self, ds: Dataset, cfg: TaskConfig) -> Any:
        # Model is constructed inside fit (needs vocabularies); nothing to build here.
        return None

    def fit(self, model: Any, ds: Dataset, cfg: TaskConfig) -> tuple[Any, dict[str, float]]:
        from linearml_erp.core.logging import get_logger

        frame = ds.frame
        top = frame[self.item_col].astype(str).value_counts().head(self.top_k).index.tolist()
        self._top = top
        known_users = set(frame[self.user_col].astype(str).unique())
        self._known_users = known_users
        try:
            tf: Any = import_module("tensorflow")
            import tensorflow_recommenders as tfrs

            users = frame[self.user_col].astype(str).to_numpy()
            items = frame[self.item_col].astype(str).to_numpy()
            unique_items = np.unique(items)
            user_vocab = tf.keras.layers.StringLookup(vocabulary=np.unique(users))
            item_vocab = tf.keras.layers.StringLookup(vocabulary=unique_items)

            user_model = tf.keras.Sequential(
                [
                    user_vocab,
                    tf.keras.layers.Embedding(user_vocab.vocabulary_size(), self.embed_dim),
                ]
            )
            item_model = tf.keras.Sequential(
                [
                    item_vocab,
                    tf.keras.layers.Embedding(item_vocab.vocabulary_size(), self.embed_dim),
                ]
            )
            item_ds = tf.data.Dataset.from_tensor_slices(unique_items).batch(128)
            metric = tfrs.metrics.FactorizedTopK(candidates=item_ds.map(item_model))
            retrieval = tfrs.tasks.Retrieval(metrics=metric)

            class TwoTower(tfrs.Model):
                def __init__(self) -> None:
                    super().__init__()
                    self.user_model = user_model
                    self.item_model = item_model
                    self.task = retrieval

                def compute_loss(self, features, training=False):
                    return self.task(self.user_model(features["u"]), self.item_model(features["i"]))

            tt = TwoTower()
            tt.compile(optimizer=tf.keras.optimizers.Adagrad(0.1))
            train = (
                tf.data.Dataset.from_tensor_slices({"u": users, "i": items})
                .shuffle(10_000)
                .batch(1024)
            )
            tt.fit(train, epochs=max(1, cfg.epochs // 3), verbose=0)

            index = tfrs.layers.factorized_top_k.BruteForce(tt.user_model, k=self.top_k)
            index.index_from_dataset(item_ds.map(lambda x: (x, tt.item_model(x))))
            _ = index(tf.constant([users[0]]))  # build
            self._mode = "tfrs"
            metrics: dict[str, float] = {
                "n_events": float(len(frame)),
                "n_items": float(len(unique_items)),
                "score_mode": 1.0,  # tfrs
            }
            # Cheap recall-like probe on a small batch (FactorizedTopK).
            try:
                probe = train.take(2)
                eval_out = tt.evaluate(probe, return_dict=True, verbose=0)
                for key, value in eval_out.items():
                    key_l = key.lower()
                    if "factorized_top_k" in key_l or "recall" in key_l or "top_k" in key_l:
                        metrics[key] = float(value)
            except Exception as eval_exc:
                get_logger(__name__).warning("retrieval.tfrs_metric_skip", error=str(eval_exc))
            return index, metrics
        except Exception as exc:
            import logging as _logging

            get_logger(__name__).warning("retrieval.popularity_fallback", error=str(exc))
            _logging.getLogger(__name__).warning(
                "retrieval TFRS failed; using popularity fallback",
                exc_info=exc,
            )
            self._mode = "popularity"
            fallback_metrics: dict[str, Any] = {
                "n_events": float(len(frame)),
                "n_items": float(frame[self.item_col].nunique()),
                "fallback": "popularity",
                "score_mode": 0.0,
            }
            return {"top": top}, fallback_metrics

    def predict(self, model: Any, ds: Dataset) -> Predictions:
        users = ds.frame[self.user_col].astype(str).drop_duplicates().to_numpy()
        top = model["top"] if isinstance(model, dict) else getattr(self, "_top", [])
        known = getattr(self, "_known_users", None)
        rows = []
        if getattr(self, "_mode", "popularity") == "tfrs":
            import tensorflow as tf

            for u in users:
                if known is not None and u not in known:
                    # Cold-start / unknown basket → popularity.
                    rows.append({self.user_col: u, "recommendations": json.dumps(top)})
                    continue
                _, items = model(tf.constant([u]))
                recs = [x.decode() if isinstance(x, bytes) else str(x) for x in items.numpy()[0]]
                rows.append({self.user_col: u, "recommendations": json.dumps(recs)})
        else:
            for u in users:
                rows.append({self.user_col: u, "recommendations": json.dumps(top)})
        out = pd.DataFrame(rows, columns=[self.user_col, "recommendations"])
        return Predictions(out, self.name, value_col="recommendations")

    def save_model(self, model: Any, path: Path) -> None:
        mode = getattr(self, "_mode", "popularity")
        (path / "mode.json").write_text(
            json.dumps(
                {
                    "mode": mode,
                    "known_users": sorted(getattr(self, "_known_users", set())),
                }
            ),
            encoding="utf-8",
        )
        # Always persist popularity for cold-start / unknown basket_id.
        (path / "popularity.json").write_text(
            json.dumps({"top": getattr(self, "_top", [])}), encoding="utf-8"
        )
        if mode == "tfrs":
            import tensorflow as tf

            tf.saved_model.save(model, str(path / "index"))

    def load_model(self, path: Path) -> Any:
        meta = json.loads((path / "mode.json").read_text(encoding="utf-8"))
        self._mode = meta["mode"]
        self._known_users = set(meta.get("known_users") or [])
        pop_path = path / "popularity.json"
        if pop_path.exists():
            self._top = json.loads(pop_path.read_text(encoding="utf-8")).get("top", [])
        else:
            self._top = []
        if self._mode == "tfrs":
            import tensorflow as tf

            return tf.saved_model.load(str(path / "index"))
        return {"top": self._top}
