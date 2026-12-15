"""Tenant context — every data pull and prediction is scoped by tenant."""

from __future__ import annotations

import hashlib
import json

from pydantic import BaseModel

from linearml_erp.core.config import get_settings


class TenantCtx(BaseModel):
    """Identifies the tenant/company a task runs for.

    ``tenant_id`` / ``company_id`` mirror the ERP's RLS scoping columns. When a
    value is ``None`` the task runs pooled across all tenants (useful for global
    models) — but data-access still applies RLS via the read-only role.
    """

    tenant_id: str | None = None
    company_id: str | None = None

    @classmethod
    def resolve(cls, tenant_id: str | None = None, company_id: str | None = None) -> TenantCtx:
        s = get_settings().tenant
        return cls(
            tenant_id=tenant_id or s.default_tenant_id,
            company_id=company_id or s.default_company_id,
        )

    def as_params(self) -> dict[str, str | None]:
        return {"tenant_id": self.tenant_id, "company_id": self.company_id}

    @property
    def slug(self) -> str:
        return f"{self.tenant_id or 'all'}__{self.company_id or 'all'}"

    @property
    def artifact_scope(self) -> str | None:
        """Opaque filesystem/registry scope; ``None`` preserves global models."""
        if self.tenant_id is None and self.company_id is None:
            return None
        identity = json.dumps(
            [self.tenant_id, self.company_id],
            ensure_ascii=True,
            separators=(",", ":"),
        )
        digest = hashlib.sha256(identity.encode("utf-8")).hexdigest()[:24]
        return f"scope-{digest}"
