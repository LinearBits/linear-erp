# linear-ml ERP task backend: FastAPI serving, Streamlit UI, Prefect worker, CLI.
#
# From linear-erp/ml: make image
FROM python:3.12.16-slim AS base

RUN python -m pip install --no-cache-dir --upgrade 'pip==26.3'

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_NO_CACHE=1 \
    UV_PYTHON_DOWNLOADS=never \
    LINEAR_ML_ENVIRONMENT=production \
    PATH="/workspace/linear-erp/ml/.venv/bin:$PATH" \
    HOME=/home/linearml \
    LINEAR_ML_DATA_DIR=/workspace/linear-erp/ml/services/erp/data \
    LINEAR_ML_CONF_DIR=/workspace/linear-erp/ml/services/erp/conf

RUN groupadd --gid 10001 linearml \
    && useradd --uid 10001 --gid 10001 --create-home \
        --home-dir /home/linearml --shell /usr/sbin/nologin linearml

WORKDIR /workspace/linear-erp/ml

FROM base AS builder

RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential \
    && rm -rf /var/lib/apt/lists/* \
    && pip install --no-cache-dir 'uv==0.13.6'

COPY --from=linearml-core /pyproject.toml /README.md /LICENSE /workspace/linear-bits/ml/packages/core/
COPY --from=linearml-core /src /workspace/linear-bits/ml/packages/core/src
COPY pyproject.toml uv.lock ./
COPY services/erp/pyproject.toml services/erp/pyproject.toml
COPY services/erp/README.md services/erp/LICENSE services/erp/NOTICE services/erp/
RUN uv sync --frozen --no-dev --no-install-project --package linearml-erp --extra all --extra tf

# Full stack incl. TensorFlow (the `all` extra). For CPU-only slim images you
# may prefer a narrower set of extras (api,ui,orchestration,monitoring).
COPY services/erp services/erp
RUN uv sync --frozen --no-dev --no-editable --package linearml-erp --extra all --extra tf

FROM base AS runtime

# faiss and numerical wheels need OpenMP; build-essential and uv stay behind.
RUN apt-get update \
    && apt-get install -y --no-install-recommends libgomp1 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=builder /workspace /workspace
RUN mkdir -p /workspace/linear-erp/ml/services/erp/data /workspace/linear-erp/ml/services/erp/conf /workspace/linear-erp/ml/mlruns \
    && chown -R 10001:10001 \
        /workspace/linear-erp/ml/services/erp/data /workspace/linear-erp/ml/services/erp/conf /workspace/linear-erp/ml/mlruns

USER 10001:10001

EXPOSE 8093 8501
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD ["python", "-c", "import os, urllib.request; port = os.environ.get('PORT') or '8093'; urllib.request.urlopen(f'http://127.0.0.1:{port}/healthz', timeout=3)"]
CMD ["sh", "-c", "exec linear-ml-erp serve --host 0.0.0.0 --port ${PORT:-8093}"]
