import os
import tempfile

_model_cache = tempfile.TemporaryDirectory(prefix="linear-labeling-tests-")
os.environ["MODEL_DIR"] = _model_cache.name
