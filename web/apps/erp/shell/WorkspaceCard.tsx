import { useState, useEffect } from 'react';
import {
  ArrowRightIcon,
  CheckIcon,
  CopyIcon,
  ExternalLinkIcon,
  MonitorSmartphoneIcon,
  MoreVerticalIcon,
} from 'lucide-react';
import {
  PopoverMenuPanel,
  popoverMenuItemClass,
  usePopoverMenu,
} from '@linearbits/design/ui/popoverMenu';
import { hueForName, initialsOf } from '@linearbits/sdk';
import { Btn, Chip, chromeText, cn, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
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
  const menu = usePopoverMenu({ align: 'right', width: 208 });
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
    menu.close();
    if (await writeTextToClipboard(workspace.tenantId)) {
      setCopied(true);
      toast.push('Copied workspace ID.', 'success');
    } else {
      toast.push('Could not copy the workspace ID.', 'error');
    }
  };
  const openSelected = () =>
    onOpen({
      tenantId: workspace.tenantId,
      ...(companyId ? { companyId } : {}),
    });

  const isSystem = workspace.tenantType === 'system';
  const normalizedRole = (workspace.role ?? '').trim().toLowerCase();
  const isOwnerRole =
    normalizedRole === 'tenant_admin' ||
    normalizedRole === 'owner' ||
    normalizedRole === 'admin' ||
    normalizedRole === 'platform_admin';

  const metadataLine = [
    isSystem ? 'Platform' : workspace.tenantType === 'personal' ? 'Personal' : 'Organization',
    workspace.role ? humanize(workspace.role) : '',
    workspace.industry ? humanize(workspace.industry) : '',
  ]
    .filter(Boolean)
    .join(' · ');

  const isSwitchingCompany = Boolean(currentCompany && companyId !== currentCompany.id);
  const primaryLabel = isSwitchingCompany
    ? 'Switch company'
    : active
      ? 'Continue'
      : 'Open workspace';
  const isList = layout === 'list';

  return (
    <article
      className={cn(
        'erp-workspace-card erp-directory__item flex min-w-0 flex-col overflow-hidden rounded-[var(--erp-card-radius)] border bg-surface-100 [background-image:var(--card-sheen,none)] shadow-[var(--card-shadow,none)] transition-[border-color,background-color,box-shadow] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] motion-reduce:transition-none',
        active
          ? 'border-border-brand/70 shadow-[var(--card-shadow-hover,none)]'
          : 'border-border-default hover:border-border-control-hover hover:bg-surface-200/30 hover:shadow-[var(--card-shadow-hover,none)]',
      )}
    >
      <div className={cn('flex min-w-0 flex-1 flex-col gap-2.5', isList ? 'px-4 py-3.5' : 'p-4')}>
        <header className="flex min-w-0 items-start justify-between gap-2.5">
          <div className="flex min-w-0 flex-1 items-start gap-2.5">
            <span
              aria-hidden="true"
              data-erp-hue={hueForName(workspace.tenantName)}
              className="erp-chip size-8 shrink-0 text-[12px] font-semibold"
            >
              {initialsOf(workspace.tenantName)}
            </span>
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-1.5">
                <h2 className="m-0 text-[15px] leading-snug font-medium text-foreground [overflow-wrap:anywhere]">
                  {workspace.tenantName}
                </h2>
                {active && <Chip tone="accent">Active</Chip>}
                {isSystem ? (
                  <Chip tone="accent">Full access</Chip>
                ) : (
                  isOwnerRole &&
                  workspace.subscriptionPlan && (
                    <Chip tone="muted">{humanize(workspace.subscriptionPlan)}</Chip>
                  )
                )}
              </div>
              <p className="mt-0.5 mb-0 text-[12px] text-foreground-lighter [overflow-wrap:anywhere]">
                {metadataLine}
              </p>
            </div>
          </div>
          <button
            tabIndex={0}
            ref={menu.anchorRef}
            type="button"
            onClick={menu.toggle}
            aria-haspopup="menu"
            aria-expanded={menu.open}
            aria-controls={menu.open ? menu.panelId : undefined}
            aria-label={`Actions for ${workspace.tenantName}`}
            title={`Actions for ${workspace.tenantName}`}
            className="grid size-7 shrink-0 place-items-center rounded-[var(--radius)] text-foreground-lighter transition-colors hover:bg-surface-200 hover:text-foreground"
          >
            <MoreVerticalIcon aria-hidden="true" className="size-4" />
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
                    'flex min-w-0 items-center justify-between gap-2 rounded-[var(--radius)] border px-2.5 py-1.5 text-[12px] transition-colors',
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
                      className="inline-flex min-w-0 max-w-[60%] items-center gap-1 font-mono text-[12px] text-foreground-light transition-colors hover:text-accent-text hover:underline"
                    >
                      <span className="truncate">{url.replace(/^https?:\/\//, '')}</span>
                      <ExternalLinkIcon aria-hidden="true" className="size-3 shrink-0" />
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
          <div className="grid min-w-0 gap-1.5">
            {listedCompany && companyHosts.length === 0 && (
              <p className="m-0 text-[12px] text-foreground-light [overflow-wrap:anywhere]">
                {currentCompany ? 'Current company: ' : ''}
                {listedCompany.name}
                {listedCompany.currency ? ` · ${listedCompany.currency}` : ''}
              </p>
            )}
            {workspace.companies.length > 1 && (
              <div className="grid min-w-0 gap-1">
                <select
                  aria-label={`Company for ${workspace.tenantName}`}
                  className={cn(
                    INPUT_CLS,
                    'erp-select h-8 min-w-0 max-w-full border-border-control bg-field text-[12px] hover:border-border-control-hover',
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
              </div>
            )}
          </div>
        ) : workspace.companies.length === 0 ? (
          <span className="text-[12px] text-foreground-lighter tabular-nums">0 companies</span>
        ) : null}
      </div>

      <div
        className={cn(
          'flex items-center justify-end gap-2 px-4 pb-3.5',
          isList && 'pt-0 @[45rem]/erp-directory:py-3.5',
        )}
      >
        <Btn
          size="xs"
          variant={active || isSwitchingCompany ? 'primary' : 'quiet'}
          className="erp-directory__open"
          icon={<ArrowRightIcon className="size-3" />}
          onClick={openSelected}
        >
          {primaryLabel}
        </Btn>
      </div>

      <PopoverMenuPanel
        menu={menu}
        role="menu"
        aria-label={`Workspace actions for ${workspace.tenantName}`}
        className="p-1"
      >
        <button
          tabIndex={0}
          type="button"
          role="menuitem"
          onClick={() => {
            menu.close();
            openSelected();
          }}
          className={popoverMenuItemClass()}
        >
          <ArrowRightIcon aria-hidden="true" className="size-3.5 text-foreground-lighter" />
          {primaryLabel}
        </button>
        {companyHost && (
          <a
            role="menuitem"
            href={ownAddress(companyHost, ERP_PATHS.posTerminal) ?? ERP_PATHS.posTerminal}
            onClick={() => menu.close()}
            className={popoverMenuItemClass()}
          >
            <MonitorSmartphoneIcon
              aria-hidden="true"
              className="size-3.5 text-foreground-lighter"
            />
            POS Terminal
          </a>
        )}
        <button
          tabIndex={0}
          type="button"
          role="menuitem"
          onClick={() => void copyId()}
          className={cn(popoverMenuItemClass(), 'mt-1 border-t border-border-muted')}
        >
          {copied ? (
            <CheckIcon aria-hidden="true" className="size-3.5 text-accent" />
          ) : (
            <CopyIcon aria-hidden="true" className="size-3.5 text-foreground-lighter" />
          )}
          {copied ? 'Copied ID' : 'Copy workspace ID'}
        </button>
      </PopoverMenuPanel>
    </article>
  );
}
