FROM python:3.12.16-slim AS base
RUN python -m pip install --no-cache-dir --upgrade 'pip==26.3'

FROM base AS builder

ENV PYTHONDONTWRITEBYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=never
WORKDIR /workspace/linear-erp/ml
RUN pip install --no-cache-dir 'uv==0.11.16'
COPY --from=linearml-core /pyproject.toml /README.md /LICENSE /workspace/linear-bits-oss/ml/packages/core/
COPY --from=linearml-core /src /workspace/linear-bits-oss/ml/packages/core/src
COPY services/erp services/erp
COPY tooling/labeling tooling/labeling
RUN uv sync --project tooling/labeling --frozen --no-dev

FROM base AS runtime

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PATH="/workspace/linear-erp/ml/tooling/labeling/.venv/bin:$PATH" \
    HOME=/home/linearml \
    LINEAR_ML_DATA_DIR=/workspace/linear-erp/ml/services/erp/data \
    LINEAR_ML_CONF_DIR=/workspace/linear-erp/ml/services/erp/conf \
    MODEL_DIR=/workspace/linear-erp/ml/labeling-cache

RUN apt-get update \
    && apt-get install -y --no-install-recommends libgomp1 \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 linearml \
    && useradd --uid 10001 --gid 10001 --create-home linearml
WORKDIR /workspace/linear-erp/ml
COPY --from=builder /workspace /workspace
RUN mkdir -p /workspace/linear-erp/ml/services/erp/data /workspace/linear-erp/ml/labeling-cache \
    && chown -R 10001:10001 /workspace/linear-erp/ml/services/erp/data /workspace/linear-erp/ml/labeling-cache
USER 10001:10001
EXPOSE 9090
CMD ["python", "-m", "linearml_erp.labeling.wsgi"]
