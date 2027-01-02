import { useMemo, useState } from 'react';
import {
  CheckIcon,
  CopyIcon,
  ExternalLinkIcon,
  MonitorIcon,
  MonitorSmartphoneIcon,
  RadioIcon,
  ShoppingCartIcon,
  SparklesIcon,
  StoreIcon,
} from 'lucide-react';
import { Navigate, useHref } from 'react-router-dom';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  Notice,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { formatCount, formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { isLiveCart, itemCount } from '../lib/customerDisplay';
import { displayChannelsSupported, useDisplaySubscriber } from '../lib/useDisplayChannel';
import { useOpenTills, useRegisters } from '../lib/usePos';

/**
 * `/erp/pos/customer-display`: live Customer Display control center and launch
 * dialog — replaces the sparse single-column `PickList` with rich register
 * status cards, live BroadcastChannel cart indicators, one-click popup/tab/URL
 * actions, and an interactive quick-launch dialog.
 */
export default function CustomerDisplayPage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const [registerId] = useQueryParam('register', '');
  const registers = useRegisters();
  const openTills = useOpenTills();
  const [blocked, setBlocked] = useState('');
  const [copiedId, setCopiedId] = useState('');
  const [launchOpen, setLaunchOpen] = useState(false);
  const [query, setQuery] = useQueryText('q');
  const screen = useHref(ERP_PATHS.posCustomerScreen);

  const rows = useMemo(() => registers.data?.items ?? [], [registers.data]);
  const registerIds = useMemo(() => rows.map((r) => String(r.id ?? '')).filter(Boolean), [rows]);
  const liveCarts = useDisplaySubscriber(registerIds);
  const sessionByReg = useMemo(() => {
    const map = new Map<string, { cashier: string; sales: number }>();
    for (const s of openTills.data?.items ?? []) {
      const rid = String(s['register_id'] ?? '');
      if (rid) {
        map.set(rid, {
          cashier: String(s['cashier_name'] ?? '').trim(),
          sales: Number(s['total_sales']) || 0,
        });
      }
    }
    return map;
  }, [openTills.data]);

  const term = query.trim().toLowerCase();
  const matches = rows.filter((register) =>
    [register['name'], register['register_number'], register['location']].some((value) =>
      String(value ?? '')
        .toLowerCase()
        .includes(term),
    ),
  );

  if (registerId) {
    return (
      <Navigate
        to={`${ERP_PATHS.posCustomerScreen}?register=${encodeURIComponent(registerId)}`}
        replace
      />
    );
  }

  const displayUrlFor = (id: string) => {
    const path = `${screen}?register=${encodeURIComponent(id)}`;
    return typeof window !== 'undefined' ? new URL(path, window.location.origin).toString() : path;
  };

  const openPopupFor = (id: string) => {
    const opened = window.open(
      `${screen}?register=${encodeURIComponent(id)}`,
      `customer-display-${id}`,
      'popup,width=1024,height=768',
    );
    setBlocked(opened === null ? id : '');
    if (opened !== null) setLaunchOpen(false);
  };

  const copyLink = async (id: string) => {
    try {
      await navigator.clipboard.writeText(displayUrlFor(id));
      setCopiedId(id);
      toast.push('Customer display link copied', 'success');
      window.setTimeout(() => setCopiedId((cur) => (cur === id ? '' : cur)), 2000);
    } catch {
      toast.push('Could not copy display link', 'error');
    }
  };

  const now = Date.now();
  const openCount = rows.filter((r) => sessionByReg.has(String(r.id ?? ''))).length;
  const activeCartCount = rows.filter((r) => {
    const cart = liveCarts[String(r.id ?? '')];
    return Boolean(cart && isLiveCart(cart, now));
  }).length;

  return (
    <ErpPage
      size="default"
      icon={MonitorSmartphoneIcon}
      eyebrow="Point of sale"
      title="Customer display"
      description="Launch a dedicated shopper-facing screen for any register, monitor live cart broadcasts, or drag a popup window onto your counter display."
      actions={
        <>
          <RefreshButton
            loading={registers.loading || openTills.loading}
            onClick={() => {
              registers.reload();
              openTills.reload();
            }}
            updatedAt={[registers.updatedAt, openTills.updatedAt]}
          />
          {rows.length > 0 && (
            <Btn
              size="sm"
              variant="primary"
              icon={<MonitorIcon className="size-3.5" />}
              onClick={() => setLaunchOpen(true)}
            >
              Quick launch
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        {!displayChannelsSupported() && (
          <Notice
            badge="Unsupported"
            badgeTone="warning"
            title="This browser cannot sync live till carts"
            description="Open the customer display in Chrome, Edge, Firefox, or Safari on the same computer as the till."
          />
        )}
        {blocked && (
          <Notice
            badge="Blocked"
            badgeTone="warning"
            title="The browser blocked the new window"
            description="Allow pop-ups for this site, or open the display directly in this tab."
            actions={
              <ButtonLink
                to={`${ERP_PATHS.posCustomerScreen}?register=${encodeURIComponent(blocked)}`}
                variant="primary"
                size="xs"
              >
                Open in this tab
              </ButtonLink>
            }
          />
        )}

        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
          <div className="flex items-center gap-3 rounded-[var(--radius)] border border-edge bg-panel px-3.5 py-2.5">
            <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
              <StoreIcon className="size-4" aria-hidden="true" />
            </span>
            <div>
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Active registers</p>
              <p className={cn(chromeText.title, 'm-0 tabular-nums text-ink')}>
                {formatCount(rows.length)}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-3 rounded-[var(--radius)] border border-edge bg-panel px-3.5 py-2.5">
            <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-goodbg text-good">
              <RadioIcon className="size-4" aria-hidden="true" />
            </span>
            <div>
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Open tills ready</p>
              <p className={cn(chromeText.title, 'm-0 tabular-nums text-ink')}>
                {formatCount(openCount)}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-3 rounded-[var(--radius)] border border-edge bg-panel px-3.5 py-2.5">
            <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-panel2 text-ink2">
              <ShoppingCartIcon className="size-4" aria-hidden="true" />
            </span>
            <div>
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Live carts broadcasting</p>
              <p className={cn(chromeText.title, 'm-0 tabular-nums text-ink')}>
                {formatCount(activeCartCount)}
              </p>
            </div>
          </div>
        </div>

        <ErpSection
          id="pick-register"
          title="Counter displays by register"
          icon={MonitorSmartphoneIcon}
          count={registers.data ? matches.length : undefined}
          padded
          landmark
          actions={
            rows.length > 1 ? (
              <SearchField
                label="Search registers"
                placeholder="Name, number, or location"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                slashFocus
                className="w-56 max-w-full"
              />
            ) : undefined
          }
        >
          {registers.error && (
            <LoadFailed
              bare
              title="Could not load the registers."
              error={registers.error}
              onRetry={registers.reload}
            />
          )}
          {registers.loading && rows.length === 0 ? (
            <ErpGrid min="19rem" aria-busy="true">
              {[0, 1].map((i) => (
                <Skeleton key={i} className="h-36 w-full" ariaLabel="Loading registers" />
              ))}
            </ErpGrid>
          ) : matches.length === 0 ? (
            <EmptyState
              className="py-8"
              icon={<MonitorSmartphoneIcon />}
              title={term && rows.length ? 'No matching registers' : 'No active registers'}
              hint={
                term && rows.length
                  ? 'Try another register name, number, or location.'
                  : 'Create a register first to pair a shopper-facing display.'
              }
              action={
                !term && can('registers:create') ? (
                  <ButtonLink to={erpModulePath('pos', 'registers')} size="xs" variant="primary">
                    Add a register
                  </ButtonLink>
                ) : undefined
              }
            />
          ) : (
            <ErpGrid as="ul" min="19rem" label="Registers">
              {matches.map((register) => {
                const id = String(register.id ?? '');
                const name = String(register['name'] ?? register['register_number'] ?? 'Register');
                const meta = [register['register_number'], register['location']]
                  .filter(Boolean)
                  .join(' · ');
                const session = sessionByReg.get(id);
                const cart = liveCarts[id];
                const cartLive = Boolean(cart && isLiveCart(cart, now));
                return (
                  <li
                    key={id}
                    className="flex flex-col justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel p-3.5 transition-colors hover:border-[var(--eh-line)]"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5">
                          <span
                            className={cn(
                              'size-2 shrink-0 rounded-full',
                              session ? 'bg-good' : 'bg-ink3/40',
                            )}
                          />
                          <h3 className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}>
                            {name}
                          </h3>
                        </div>
                        {meta && (
                          <p className={cn(chromeText.xs, 'm-0 mt-0.5 truncate text-ink3')}>
                            {meta}
                          </p>
                        )}
                      </div>
                      <span
                        className={cn(
                          chromeText.xs,
                          'shrink-0 rounded-full px-2 py-0.5 font-medium',
                          session ? 'bg-goodbg text-good' : 'bg-panel2 text-ink3',
                        )}
                      >
                        {session ? `Open · ${session.cashier || 'Active'}` : 'Closed'}
                      </span>
                    </div>

                    <div className="rounded-[var(--radius)] border border-edge/70 bg-panel2/50 px-3 py-2">
                      {cartLive && cart ? (
                        <div className="flex items-center justify-between gap-2">
                          <span
                            className={cn(
                              chromeText.xs,
                              'inline-flex items-center gap-1.5 font-medium text-[var(--eh-ink)]',
                            )}
                          >
                            <SparklesIcon className="size-3.5" aria-hidden="true" />
                            Live cart · {formatCount(itemCount(cart.lines))} items
                          </span>
                          <strong className={cn(chromeText.sm, 'erp-num text-ink')}>
                            {cart.total !== null
                              ? formatMoney(cart.total, cart.currency || currency)
                              : '—'}
                          </strong>
                        </div>
                      ) : (
                        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                          {session
                            ? 'Display synced & ready — waiting for next scan on this register.'
                            : 'Shows store welcome banner until a till opens on this register.'}
                        </p>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5">
                      <Btn
                        size="xs"
                        variant="primary"
                        aria-label={name}
                        icon={<MonitorIcon className="size-3.5" />}
                        onClick={() => openPopupFor(id)}
                      >
                        Launch popup
                      </Btn>
                      <ButtonLink
                        size="xs"
                        variant="ghost"
                        to={`${ERP_PATHS.posCustomerScreen}?register=${encodeURIComponent(id)}`}
                        icon={<ExternalLinkIcon className="size-3" />}
                      >
                        Full tab
                      </ButtonLink>
                      <Btn
                        size="xs"
                        variant="quiet"
                        className="ms-auto"
                        icon={
                          copiedId === id ? (
                            <CheckIcon className="size-3 text-good" />
                          ) : (
                            <CopyIcon className="size-3" />
                          )
                        }
                        onClick={() => void copyLink(id)}
                      >
                        {copiedId === id ? 'Copied' : 'Copy URL'}
                      </Btn>
                    </div>
                  </li>
                );
              })}
            </ErpGrid>
          )}
        </ErpSection>
      </ErpStack>

      <ErpDialog
        open={launchOpen}
        onClose={() => setLaunchOpen(false)}
        size="medium"
        hue="emerald"
        title="Launch customer display"
        subtitle="Pick the register facing the customer to open its synced screen."
        footer={<ErpDialogCancel>Close</ErpDialogCancel>}
      >
        <ul
          aria-label="Choose register for customer display"
          className="m-0 flex list-none flex-col gap-1.5 p-0"
        >
          {rows.map((register) => {
            const id = String(register.id ?? '');
            const name = String(register['name'] ?? register['register_number'] ?? 'Register');
            const session = sessionByReg.get(id);
            return (
              <li key={id}>
                <button
                  tabIndex={0}
                  type="button"
                  onClick={() => openPopupFor(id)}
                  className={cn(
                    focusRing,
                    'flex w-full items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2.5 text-start transition-colors hover:border-[var(--eh-line)] hover:bg-panel2/60 active:scale-[0.99]',
                  )}
                >
                  <div className="min-w-0">
                    <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                      {name}
                    </span>
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {session ? `Open till · ${session.cashier}` : 'Register idle'}
                    </span>
                  </div>
                  <span
                    className={cn(
                      chromeText.xs,
                      'inline-flex shrink-0 items-center gap-1 font-medium text-[var(--eh-ink)]',
                    )}
                  >
                    <MonitorIcon className="size-3.5" />
                    Open screen
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </ErpDialog>
    </ErpPage>
  );
}
