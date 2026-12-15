# linear-ml ERP task backend: FastAPI serving, Streamlit UI, Prefect worker, CLI.
#
# From linear-erp/ml: make image
FROM python:3.12.16-slim AS base

RUN python -m pip install --no-cache-dir --upgrade 'pip==26.3'

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_PYTHON_DOWNLOADS=never \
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
    && pip install --no-cache-dir 'uv==0.11.16'

COPY --from=linearml-core /pyproject.toml /README.md /LICENSE /workspace/linear-bits-oss/ml/packages/core/
COPY --from=linearml-core /src /workspace/linear-bits-oss/ml/packages/core/src
COPY pyproject.toml uv.lock ./
COPY services/erp/pyproject.toml services/erp/pyproject.toml
COPY services/erp/README.md services/erp/LICENSE services/erp/NOTICE services/erp/
RUN uv sync --frozen --no-dev --no-install-project --package linearml-erp --extra all --extra tf

# Full stack incl. TensorFlow (the `all` extra). For CPU-only slim images you
# may prefer a narrower set of extras (api,ui,orchestration,monitoring).
COPY services/erp services/erp
RUN uv sync --frozen --no-dev --package linearml-erp --extra all --extra tf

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
CMD ["linear-ml-erp", "serve", "--host", "0.0.0.0", "--port", "8093"]
