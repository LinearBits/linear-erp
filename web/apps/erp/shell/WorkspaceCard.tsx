import { useState, useEffect } from 'react';
import {
  ArrowRightIcon,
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
  layout = 'cards',
  onOpen,
}: {
  readonly workspace: ErpWorkspaceSummary;
  readonly active: boolean;
  readonly activeCompanyId?: string | undefined;
  readonly matchedCompanyId?: string | undefined;
  readonly baseDomain?: string | undefined;
  readonly layout?: 'cards' | 'list' | undefined;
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

  const metadataLine = [
    workspace.tenantType === 'personal' ? 'Personal' : 'Organization',
    workspace.role ? humanize(workspace.role) : '',
    workspace.industry ? humanize(workspace.industry) : '',
    workspace.subscriptionPlan ? humanize(workspace.subscriptionPlan) : '',
  ]
    .filter(Boolean)
    .join(' · ');

  const isList = layout === 'list';

  return (
    <article
      className={cn(
        'erp-workspace-card erp-directory__item flex min-w-0 flex-col overflow-hidden rounded-[var(--erp-card-radius)] border bg-surface-100 [background-image:var(--card-sheen,none)] shadow-[var(--card-shadow,none)] transition-[border-color,background-color,box-shadow] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] motion-reduce:transition-none',
        active
          ? 'border-border-brand/70 shadow-[var(--card-shadow-hover,none)]'
          : 'border-border-default hover:border-border-control-hover hover:shadow-[var(--card-shadow-hover,none)]',
      )}
    >
      <div className={cn('flex min-w-0 flex-1 flex-col gap-3', isList ? 'px-5 py-4' : 'p-5')}>
        <header className="flex min-w-0 items-start justify-between gap-2">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="m-0 text-[15px] font-medium leading-snug text-foreground [overflow-wrap:anywhere]">
                {workspace.tenantName}
              </h2>
              {active && <Chip tone="accent">Active</Chip>}
            </div>
            <p className="mt-0.5 mb-0 text-[12px] text-foreground-lighter [overflow-wrap:anywhere]">
              {metadataLine}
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
                    'flex items-center justify-between gap-2 rounded-[var(--radius)] border px-2.5 py-1.5 text-[12px] transition-colors',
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
            className="inline-flex max-w-full items-center gap-1 truncate font-mono text-[12px] text-foreground-light hover:text-accent-text hover:underline"
          >
            <span className="truncate">{subdomainUrl.replace(/^https?:\/\//, '')}</span>
            <ExternalLinkIcon
              aria-hidden="true"
              className="size-3 shrink-0 text-foreground-muted"
            />
          </a>
        )}

        {(listedCompany && companyHosts.length === 0) || workspace.companies.length > 1 ? (
          <div className="grid min-w-0 gap-2">
            {listedCompany && companyHosts.length === 0 && (
              <p className="m-0 text-[12px] text-foreground-light [overflow-wrap:anywhere]">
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
                  {workspace.companies.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                      {c.currency ? ` (${c.currency})` : ''}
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
        ) : workspace.companies.length === 0 ? (
          <span className="text-[12px] text-foreground-lighter tabular-nums">0 companies</span>
        ) : null}
      </div>

      <footer
        className={cn(
          'flex flex-wrap items-center justify-between gap-2 border-border-muted px-5 py-2.5',
          isList
            ? 'border-t bg-surface-75/70 @[45rem]/erp-directory:border-t-0 @[45rem]/erp-directory:bg-transparent @[45rem]/erp-directory:py-4'
            : 'mt-auto border-t bg-surface-75/70',
        )}
      >
        <Btn
          size="sm"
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
            className="inline-flex h-7 items-center gap-1.5 rounded-[var(--radius)] border border-border-control bg-control px-2.5 text-[12px] font-medium text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-foreground"
          >
            <MonitorSmartphoneIcon aria-hidden="true" className="size-3.5" strokeWidth={1.5} />
            POS Terminal
          </a>
        )}
      </footer>
    </article>
  );
}
