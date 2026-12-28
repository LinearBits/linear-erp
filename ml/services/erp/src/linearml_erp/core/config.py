"""Typed application settings (pydantic-settings).

Environment variables use the ``LINEAR_ML_`` prefix and ``__`` as the nested
delimiter, e.g. ``LINEAR_ML_DB__URL`` sets ``settings.db.url``.
"""

from __future__ import annotations

import os
import re
from functools import lru_cache
from pathlib import Path
from typing import Self

from linearml_core.config import resolve_environment
from pydantic import BaseModel, Field, field_validator, model_validator
from pydantic_settings import BaseSettings, SettingsConfigDict

# services/erp/conf in the hub repo layout (config.py lives at
# services/erp/src/linearml_erp/core/).
_DEFAULT_CONF_DIR = Path(__file__).resolve().parents[3] / "conf"
_PG_IDENT_RE = re.compile(r"^[a-z_][a-z0-9_]{0,62}$")


class DBSettings(BaseModel):
    """Postgres connection. Use a READ-ONLY role for the ERP database."""

    url: str = Field(default="postgresql+psycopg://localhost:5432/linearbits", repr=False)
    ml_schema: str = "erp"  # ERP schema holds ml_* predictions/metadata tables
    connect_timeout: int = 10
    statement_timeout_ms: int = 60_000
    pool_size: int = 5
    # The ERP enforces FORCE RLS via current_setting('app.tenant_id'). Reads set
    # that GUC per-transaction. No session setting lifts tenant isolation, so
    # pooled (all-tenant) reads see every tenant's rows only when ``url``
    # connects as a role with BYPASSRLS (a read-only role made for pooled
    # training). Off by default: a tenant-less read then matches no tenant rows.
    pooled_bypass_rls: bool = False

    @field_validator("ml_schema")
    @classmethod
    def _validate_ml_schema(cls, value: str) -> str:
        if not _PG_IDENT_RE.fullmatch(value):
            raise ValueError(
                f"invalid Postgres schema identifier {value!r}: must match {_PG_IDENT_RE.pattern}"
            )
        return value


class MLflowSettings(BaseModel):
    # Local default matches the compose host publish (5001). Inside Docker the
    # compose env overrides this to the internal ``http://mlflow:5000``.
    tracking_uri: str = "http://localhost:5001"
    registry_uri: str | None = None
    experiment: str = "linear-ml"


class TenantSettings(BaseModel):
    default_tenant_id: str | None = None
    default_company_id: str | None = None


class LabelingSettings(BaseModel):
    url: str = "http://localhost:8085"
    api_key: str | None = Field(default=None, repr=False)


class APISettings(BaseModel):
    """Serving-API auth + tenant enforcement.

    The ML service sits behind the ERP, which is the trusted caller. ``api_key``
    is a shared secret the ERP sends as ``Authorization: Bearer <key>``; when it
    is unset, auth is disabled in development and startup fails in production.
    Production tenant scope comes only from trusted ERP headers. Development
    retains the request-body fallback for local compatibility.

    Accepts nested ``LINEAR_ML_API__API_KEY`` or flat ``LINEAR_ML_API_KEY`` (pad).
    """

    api_key: str | None = Field(default=None, repr=False)
    # When true, /predict and /train must carry a tenant (header or body); the
    # network API refuses pooled all-tenant scoring.
    require_tenant: bool = False
    tenant_header: str = "X-Tenant-Id"
    company_header: str = "X-Company-Id"


class UISettings(BaseModel):
    """Browser-facing URLs for the Streamlit hub's deep-links.

    These are the addresses the operator's browser hits, so they default to
    ``localhost:<port>`` even inside Docker. Do NOT reuse ``mlflow.tracking_uri``
    here: in compose that points at the Docker-internal ``http://mlflow:5000``,
    which a browser can't reach. Override per-deployment via ``LINEAR_ML_UI__*``.
    """

    # 5001 avoids the common macOS AirPlay collision on host port 5000.
    mlflow_url: str = "http://localhost:5001"
    prefect_url: str = "http://localhost:4200"
    label_studio_url: str = "http://localhost:8085"
    minio_url: str = "http://localhost:9001"
    api_url: str = "http://localhost:8093"
    # Sibling hub services, pinged by the "Hub Overview" page. In compose these
    # are overridden to the in-network hostnames (http://pad-api:8092, etc.);
    # the operator's browser never talks to them directly (server-side fetch).
    pad_url: str = "http://localhost:8092"
    resume_url: str = "http://localhost:8091"


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_prefix="LINEAR_ML_",
        env_nested_delimiter="__",
        env_file=".env",
        env_file_encoding="utf-8",
        extra="ignore",
    )

    db: DBSettings = Field(default_factory=DBSettings)
    mlflow: MLflowSettings = Field(default_factory=MLflowSettings)
    tenant: TenantSettings = Field(default_factory=TenantSettings)
    labeling: LabelingSettings = Field(default_factory=LabelingSettings)
    api: APISettings = Field(default_factory=APISettings)
    ui: UISettings = Field(default_factory=UISettings)
    environment: str = Field(default_factory=resolve_environment)

    # When true, tasks fall back to synthetic data if the DB is empty/unreachable.
    # Default OFF: production must train on real ERP data and fail loudly if a
    # query returns nothing. Tests/dev opt in via LINEAR_ML_USE_SYNTHETIC=true.
    use_synthetic: bool = False
    # Pandera coercion/validation of loaded frames against the FeatureSpec.
    validate_data: bool = True
    # Compute an Evidently drift report after every scoring run.
    monitor_on_score: bool = False
    # Opt-in: route predictions into the ERP's OWN tables (ai_predictions,
    # customers.ai_segment*, pgvector) instead of the safe
    # ml-owned schema. Requires a WRITABLE role. Default OFF so scoring never
    # mutates ERP business data unless an operator explicitly enables it.
    write_to_erp: bool = False
    log_level: str = "INFO"
    data_dir: Path = Path("data")
    # Hydra-style per-task configs (conf/task/<name>.yaml). Defaults to
    # services/erp/conf; override with LINEAR_ML_CONF_DIR.
    conf_dir: Path = _DEFAULT_CONF_DIR

    @model_validator(mode="after")
    def _alias_flat_api_key(self) -> Self:
        """Copy pad's ``LINEAR_ML_API_KEY`` when the nested key is unset."""
        if (self.api.api_key or "").strip():
            return self
        flat = (os.getenv("LINEAR_ML_API_KEY") or "").strip()
        if not flat:
            return self
        return self.model_copy(update={"api": self.api.model_copy(update={"api_key": flat})})

    def data_path(self, *parts: str) -> Path:
        p = self.data_dir.joinpath(*parts)
        p.parent.mkdir(parents=True, exist_ok=True)
        return p


@lru_cache
def get_settings() -> Settings:
    """Cached settings singleton."""
    return Settings()
