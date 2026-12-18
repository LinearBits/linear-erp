import { useState } from 'react';
import { ArrowRight, Building2, MonitorSmartphone } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import { humanize } from '@erp/kit/entity';
import type { ErpWorkspaceSummary } from '@erp/platform/bridgeApi';
import { buildWorkspaceSubdomainUrl } from '@erp/platform/workspaceSubdomain';
import { ERP_PATHS } from '@erp/erpPaths';

export function WorkspaceCard({
  workspace,
  active,
  activeCompanyId,
  matchedCompanyId,
  baseDomain,
  onOpen,
}: {
  readonly workspace: ErpWorkspaceSummary;
  readonly active: boolean;
  readonly activeCompanyId?: string | undefined;
  readonly matchedCompanyId?: string | undefined;
  readonly baseDomain?: string | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
}) {
  const [choice, setChoice] = useState<{
    readonly companyId: string;
    readonly hint: string | undefined;
  }>();
  const currentCompany = active
    ? workspace.companies.find((company) => company.id === activeCompanyId)
    : undefined;
  const defaultCompany =
    workspace.companies.find((company) => company.id === workspace.defaultCompanyId) ??
    workspace.companies[0];
  const company =
    (choice?.hint === matchedCompanyId
      ? workspace.companies.find((candidate) => candidate.id === choice?.companyId)
      : undefined) ??
    workspace.companies.find((candidate) => candidate.id === matchedCompanyId) ??
    currentCompany ??
    defaultCompany;
  const companyId = company?.id ?? '';
  const listedCompany = currentCompany ?? (workspace.companies.length === 1 ? company : undefined);
  const subdomainUrl = workspace.host
    ? buildWorkspaceSubdomainUrl(workspace.host, ERP_PATHS.home, { baseDomain })
    : null;
  const posUrl = workspace.host
    ? buildWorkspaceSubdomainUrl(workspace.host, ERP_PATHS.posTerminal, { baseDomain })
    : null;
  const initials = workspace.tenantName
    .split(/\s+/)
    .map((w) => w[0])
    .join('')
    .slice(0, 2)
    .toUpperCase();
  return (
    <article
      className={cn(
        'erp-workspace-card erp-directory__item flex min-w-0 flex-col gap-3 rounded-[var(--radius)] border bg-surface-100 p-4 transition-colors',
        active ? 'border-border-brand' : 'border-border-default hover:border-border-control-hover',
      )}
    >
      <header className="flex min-w-0 items-start gap-2.5">
        <span
          aria-hidden="true"
          className="grid size-9 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-200 text-sm font-medium text-ink2"
        >
          {initials || <Building2 className="size-4" />}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <h2 className={cn(chromeText.sm, '[overflow-wrap:anywhere] font-semibold text-ink')}>
              {workspace.tenantName}
            </h2>
            <Chip tone={workspace.tenantType === 'personal' ? 'accent' : 'muted'}>
              {workspace.tenantType === 'personal' ? 'Personal' : 'Organization'}
            </Chip>
            {active && <Chip tone="accent">Open</Chip>}
          </div>
          <p className={cn(chromeText.xs, 'mt-1 [overflow-wrap:anywhere] text-ink3')}>
            {[workspace.role, workspace.industry, workspace.subscriptionPlan]
              .filter((v): v is string => Boolean(v))
              .map(humanize)
              .join(' · ')}
          </p>
          {subdomainUrl && (
            <a
              href={subdomainUrl}
              className={cn(
                chromeText.xs,
                'mt-0.5 block truncate font-mono text-accent hover:underline',
              )}
            >
              {subdomainUrl.replace(/^https?:\/\//, '')}
            </a>
          )}
        </div>
      </header>
      <div className="grid min-w-0 gap-1.5">
        <span className={cn(chromeText.xs, 'font-medium tabular-nums text-ink2')}>
          {workspace.companies.length} {workspace.companies.length === 1 ? 'company' : 'companies'}
        </span>
        {listedCompany && (
          <p className={cn(chromeText.xs, '[overflow-wrap:anywhere] text-ink3')}>
            {currentCompany ? 'Current company: ' : ''}
            {listedCompany.name}
            {listedCompany.currency ? ` · ${listedCompany.currency}` : ''}
          </p>
        )}
        {workspace.companies.length > 1 && (
          <Field label="Company" dense>
            <select
              aria-label={`Company for ${workspace.tenantName}`}
              className={cn(
                INPUT_CLS,
                'erp-select min-w-0 max-w-full border-border-control bg-field hover:border-border-control-hover',
              )}
              value={companyId}
              onChange={(event) =>
                setChoice({
                  companyId: event.target.value,
                  hint: matchedCompanyId,
                })
              }
            >
              {workspace.companies.map((company) => (
                <option key={company.id} value={company.id}>
                  {company.name}
                  {company.currency ? ` (${company.currency})` : ''}
                </option>
              ))}
            </select>
            {matchedCompanyId && matchedCompanyId === companyId && (
              <span className={cn(chromeText.xs, 'text-ink3')}>Company matched your search.</span>
            )}
          </Field>
        )}
      </div>
      <div className="mt-auto flex flex-wrap items-center gap-2">
        <Btn
          variant={active ? 'primary' : 'quiet'}
          className="erp-directory__open"
          icon={<ArrowRight className="size-3.5" />}
          onClick={() =>
            onOpen({
              tenantId: workspace.tenantId,
              ...(companyId ? { companyId } : {}),
            })
          }
        >
          {currentCompany && companyId !== currentCompany.id
            ? 'Switch company'
            : active
              ? 'Continue'
              : 'Open workspace'}
        </Btn>
        {posUrl && (
          <a
            href={posUrl}
            className="inline-flex h-7 items-center gap-1 rounded-[var(--radius)] border border-border-control bg-control px-2.5 text-xs font-medium text-ink2 transition-colors hover:border-border-control-hover hover:text-ink"
          >
            <MonitorSmartphone aria-hidden="true" className="size-3.5" />
            POS Terminal
          </a>
        )}
      </div>
    </article>
  );
}
