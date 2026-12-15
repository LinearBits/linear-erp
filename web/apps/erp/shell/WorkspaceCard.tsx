import { useState } from 'react';
import { ArrowRight, Building2 } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  ProgressRingSvg,
} from '@linearbits/sdk/ui';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import { humanize } from '@erp/kit/entity';
import type { ErpWorkspaceSummary } from '@erp/platform/bridgeApi';

export function WorkspaceCard({
  workspace,
  active,
  activeCompanyId,
  matchedCompanyId,
  onOpen,
}: {
  readonly workspace: ErpWorkspaceSummary;
  readonly active: boolean;
  readonly activeCompanyId?: string | undefined;
  readonly matchedCompanyId?: string | undefined;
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
  const initials = workspace.tenantName
    .split(/\s+/)
    .map((w) => w[0])
    .join('')
    .slice(0, 2)
    .toUpperCase();
  return (
    <article
      className={cn(
        'erp-workspace-card flex flex-col gap-2 rounded-[var(--radius)] border bg-panel p-3',
        active ? 'border-accent' : 'border-edge',
      )}
    >
      <header className="flex items-start gap-2.5">
        <span
          aria-hidden="true"
          className="grid size-9 shrink-0 place-items-center rounded-[var(--radius)] bg-accent text-sm font-semibold text-accent-contrast"
        >
          {initials || <Building2 className="size-4" />}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <h2 className={cn(chromeText.sm, 'wrap-break-word font-semibold text-ink')}>
              {workspace.tenantName}
            </h2>
            <Chip tone={workspace.tenantType === 'personal' ? 'accent' : 'muted'}>
              {workspace.tenantType === 'personal' ? 'Personal' : 'Organization'}
            </Chip>
          </div>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[workspace.role, workspace.industry, workspace.subscriptionPlan]
              .filter((v): v is string => Boolean(v))
              .map(humanize)
              .join(' · ')}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {workspace.companies.length > 0 && (
            <span
              title={`${workspace.companies.length} ${workspace.companies.length === 1 ? 'company' : 'companies'}`}
              className="inline-flex items-center gap-1 rounded-full border border-edge/70 bg-panel2/50 px-1.5 py-0.5 text-[10px] font-medium tabular-nums text-ink3"
            >
              <ProgressRingSvg
                value={active ? 100 : 60}
                max={100}
                size={14}
                strokeWidth={2}
                tone={active ? 'good' : 'accent'}
              />
              <span>{workspace.companies.length}</span>
            </span>
          )}
          {active && (
            <span
              className={cn(
                chromeText.xs,
                'rounded-full bg-accent px-2 py-0.5 font-medium text-accent-contrast',
              )}
            >
              Open
            </span>
          )}
        </div>
      </header>
      {listedCompany && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {currentCompany ? 'Current company: ' : ''}
          {listedCompany.name}
          {listedCompany.currency ? ` · ${listedCompany.currency}` : ''}
        </p>
      )}
      {workspace.companies.length > 1 && (
        <Field label="Company" dense>
          <select
            aria-label={`Company for ${workspace.tenantName}`}
            className={cn(INPUT_CLS, 'erp-select')}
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
      <Btn
        variant="primary"
        className="mt-auto self-start"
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
    </article>
  );
}
