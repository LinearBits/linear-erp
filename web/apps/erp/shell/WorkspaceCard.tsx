import { useState, useEffect } from 'react';
import {
  ArrowRightIcon,
  Building2Icon,
  CheckIcon,
  CopyIcon,
  ExternalLinkIcon,
  MonitorSmartphoneIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import { humanize } from '@erp/kit/entity';
import type { ErpWorkspaceSummary } from '@erp/platform/bridgeApi';
import { buildWorkspaceSubdomainUrl } from '@erp/platform/workspaceSubdomain';
import { ERP_PATHS } from '@erp/erpPaths';
import { writeTextToClipboard } from '@erp/components/CopyButton';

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
  const [copied, setCopied] = useState(false);
  const toast = useToast();
  useEffect(() => {
    if (!copied) return;
    const id = window.setTimeout(() => setCopied(false), 1500);
    return () => window.clearTimeout(id);
  }, [copied]);
  const companyHosts = workspace.companies.filter((c) => Boolean(c.host));
  const companyHost = company?.host || (companyHosts.length === 0 ? workspace.host : undefined);
  // A single-machine install answers on localhost alone.
  const ownAddress = (host: string, path: string = ERP_PATHS.home) =>
    baseDomain === 'localhost' ? null : buildWorkspaceSubdomainUrl(host, path, { baseDomain });
  const subdomainUrl = companyHost ? ownAddress(companyHost) : null;
  const copyId = async () => {
    if (await writeTextToClipboard(workspace.tenantId)) setCopied(true);
    else toast.push('Could not copy the workspace ID.', 'error');
  };
  const initials = workspace.tenantName
    .split(/\s+/)
    .map((w) => w[0])
    .join('')
    .slice(0, 2)
    .toUpperCase();
  return (
    <article
      className={cn(
        'erp-workspace-card erp-directory__item flex min-w-0 flex-col overflow-hidden rounded-[var(--radius)] border bg-surface-100 transition-colors',
        active
          ? 'border-border-brand'
          : 'border-border-default hover:border-border-control-hover hover:bg-surface-200/40',
      )}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-4 p-5">
        <header className="flex min-w-0 items-start gap-3">
          <span
            aria-hidden="true"
            className="grid size-9 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-xs font-medium text-foreground-light"
          >
            {initials || <Building2Icon className="size-4" strokeWidth={1.5} />}
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <h2
                className={cn(
                  chromeText.sm,
                  '[overflow-wrap:anywhere] font-medium text-foreground',
                )}
              >
                {workspace.tenantName}
              </h2>
              <Chip tone={workspace.tenantType === 'personal' ? 'accent' : 'muted'}>
                {workspace.tenantType === 'personal' ? 'Personal' : 'Organization'}
              </Chip>
              {active && <Chip tone="accent">Active</Chip>}
            </div>
            <p
              className={cn(
                chromeText.xs,
                'mt-0.5 [overflow-wrap:anywhere] text-foreground-lighter',
              )}
            >
              {[workspace.role, workspace.industry, workspace.subscriptionPlan]
                .filter((v): v is string => Boolean(v))
                .map(humanize)
                .join(' · ')}
            </p>
          </div>
          <button
            tabIndex={0}
            type="button"
            onClick={() => void copyId()}
            title="Copy workspace ID"
            aria-label={`Copy ID for ${workspace.tenantName}`}
            className="grid size-7 shrink-0 place-items-center rounded-[var(--radius)] text-foreground-lighter transition-colors hover:bg-surface-200 hover:text-foreground"
          >
            {copied ? (
              <CheckIcon className="size-3.5 text-accent" />
            ) : (
              <CopyIcon className="size-3.5" />
            )}
          </button>
        </header>
        {companyHosts.length > 0 && (
          <ul className="grid gap-1.5" aria-label={`Companies in ${workspace.tenantName}`}>
            {companyHosts.map((c) => {
              const url = ownAddress(c.host!);
              const isCurrent = active && c.id === activeCompanyId;
              return (
                <li
                  key={c.id}
                  className={cn(
                    'flex items-center justify-between gap-2 rounded-[var(--radius)] border px-2.5 py-1.5 text-xs transition-colors',
                    isCurrent
                      ? 'border-border-brand bg-surface-75'
                      : 'border-border-muted bg-surface-75/60 hover:border-border-control-hover hover:bg-surface-200',
                  )}
                >
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => onOpen({ tenantId: workspace.tenantId, companyId: c.id })}
                    className="flex min-w-0 flex-1 items-center gap-2 text-start font-medium text-foreground"
                  >
                    <span
                      aria-hidden="true"
                      className={cn(
                        'size-1.5 shrink-0 rounded-full',
                        isCurrent ? 'bg-accent' : 'bg-foreground-muted',
                      )}
                    />
                    <span className="truncate">{c.name}</span>
                  </button>
                  {url && (
                    <a
                      href={url}
                      className="inline-flex shrink-0 items-center gap-1 font-mono text-[12px] text-foreground-light transition-colors hover:text-accent-text hover:underline"
                    >
                      {url.replace(/^https?:\/\//, '')}
                      <ExternalLinkIcon aria-hidden="true" className="size-3" />
                    </a>
                  )}
                </li>
              );
            })}
          </ul>
        )}
        {companyHosts.length === 0 && subdomainUrl && (
          <a
            href={subdomainUrl}
            className={cn(
              chromeText.xs,
              'inline-flex items-center gap-1 truncate font-mono text-foreground-light hover:text-accent-text hover:underline',
            )}
          >
            {subdomainUrl.replace(/^https?:\/\//, '')}
          </a>
        )}
        <div className="grid min-w-0 gap-1.5">
          <span className="heading-meta text-foreground-lighter tabular-nums">
            {workspace.companies.length}{' '}
            {workspace.companies.length === 1 ? 'company' : 'companies'}
          </span>
          {listedCompany && companyHosts.length === 0 && (
            <p className={cn(chromeText.xs, '[overflow-wrap:anywhere] text-foreground-light')}>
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
                <span className={cn(chromeText.xs, 'text-foreground-lighter')}>
                  Company matched your search.
                </span>
              )}
            </Field>
          )}
        </div>
      </div>
      <footer className="mt-auto flex flex-wrap items-center justify-between gap-2 border-t border-border-muted bg-surface-75 px-5 py-2.5">
        <Btn
          variant={active ? 'primary' : 'quiet'}
          className="erp-directory__open"
          icon={<ArrowRightIcon className="size-3.5" />}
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
        {companyHost && (
          <a
            href={ownAddress(companyHost, ERP_PATHS.posTerminal) ?? ERP_PATHS.posTerminal}
            className="inline-flex h-7 items-center gap-1 rounded-[var(--radius)] border border-border-control bg-control px-2.5 text-xs font-medium text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-foreground"
          >
            <MonitorSmartphoneIcon aria-hidden="true" className="size-3.5" strokeWidth={1.5} />
            POS Terminal
          </a>
        )}
      </footer>
    </article>
  );
}
