import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { CommandIcon, PauseCircleIcon, PackageIcon, SearchIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpDialog } from '@erp/components/ErpDialog';
import { loadPosProducts } from '../lib/posCatalogReads';
import { parkedTitle, type ParkedCart } from '../lib/parked';
import { holdAgeLabel } from './ParkedOrdersDialog';

export interface PosPaletteAction {
  readonly id: string;
  readonly label: string;
  readonly group: 'Cart' | 'Lookup' | 'Drawer' | 'View';
  readonly keywords?: string | undefined;
  readonly shortcut?: string | undefined;
  readonly icon: ReactNode;
  readonly disabled?: boolean | undefined;
  readonly run: () => void;
}

interface PaletteEntry {
  readonly key: string;
  readonly section: string;
  readonly label: string;
  readonly detail?: string | undefined;
  readonly shortcut?: string | undefined;
  readonly icon: ReactNode;
  readonly run: () => void;
}

/**
 * Instant POS Command Palette (`⌘K` / `Ctrl+K`): searches POS actions,
 * parked orders, and live catalog products with keyboard ↑/↓/Enter navigation.
 */
export function PosCommandPalette({
  open,
  actions,
  carts,
  currency,
  onResumeCart,
  onAddProduct,
  onClose,
}: {
  readonly open: boolean;
  readonly actions: readonly PosPaletteAction[];
  readonly carts: readonly ParkedCart[];
  readonly currency: string;
  readonly onResumeCart: (cartId: string) => void;
  readonly onAddProduct: (product: ErpRecord) => void;
  readonly onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const [debounced, setDebounced] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);

  useEffect(() => {
    if (!open) return;
    setQuery('');
    setDebounced('');
    setActiveIndex(0);
  }, [open]);

  useEffect(() => {
    const trimmed = query.trim();
    if (trimmed.length < 2) {
      setDebounced('');
      return;
    }
    const timer = window.setTimeout(() => setDebounced(trimmed), 150);
    return () => window.clearTimeout(timer);
  }, [query]);

  const productMatches = useErpResource(
    open && debounced.length >= 2 ? `pos:palette-products:${debounced}` : null,
    (signal) =>
      loadPosProducts({
        query: debounced,
        category: '',
        often: false,
        oftenSold: [],
        page: 0,
        pageSize: 8,
        signal,
      }),
  );

  const entries = useMemo<readonly PaletteEntry[]>(() => {
    const needle = query.trim().toLowerCase();
    const out: PaletteEntry[] = [];
    for (const action of actions) {
      if (action.disabled) continue;
      if (needle) {
        const hay =
          `${action.label} ${action.group} ${action.keywords ?? ''} ${action.shortcut ?? ''}`.toLowerCase();
        if (!hay.includes(needle)) continue;
      }
      out.push({
        key: `act:${action.id}`,
        section: action.group,
        label: action.label,
        shortcut: action.shortcut,
        icon: action.icon,
        run: () => {
          onClose();
          action.run();
        },
      });
    }
    const now = Date.now();
    for (const cart of carts) {
      const title = parkedTitle(cart);
      if (
        needle &&
        !`${title} ${cart.customerName} ${cart.note ?? ''}`.toLowerCase().includes(needle)
      ) {
        continue;
      }
      out.push({
        key: `cart:${cart.id}`,
        section: 'Parked orders',
        label: `Resume ${title}`,
        detail: holdAgeLabel(cart.parkedAt, now) || undefined,
        icon: <PauseCircleIcon className="size-3.5 text-ink3" />,
        run: () => {
          onClose();
          onResumeCart(cart.id);
        },
      });
    }
    if (debounced.length >= 2) {
      for (const product of productMatches.data?.items ?? []) {
        const id = String(product.id ?? '');
        const priceNum = Number(product['price']);
        out.push({
          key: `prod:${id}`,
          section: 'Products',
          label: String(product['name'] ?? product['sku'] ?? 'Product'),
          detail: [
            typeof product['sku'] === 'string' && product['sku'] ? product['sku'] : '',
            Number.isFinite(priceNum) ? formatMoney(priceNum, currency || undefined) : '',
          ]
            .filter(Boolean)
            .join(' · '),
          icon: <PackageIcon className="size-3.5 text-ink3" />,
          run: () => {
            onClose();
            onAddProduct(product);
          },
        });
      }
    }
    return out;
  }, [
    actions,
    carts,
    currency,
    debounced,
    onAddProduct,
    onClose,
    onResumeCart,
    productMatches.data,
    query,
  ]);

  const clampedIndex = entries.length === 0 ? 0 : Math.min(activeIndex, entries.length - 1);

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      hue="emerald"
      padded={false}
      title="POS Command Palette"
      subtitle="Run any till action, recall parked carts, or add products"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <CommandIcon className="size-4" aria-hidden="true" />
        </span>
      }
    >
      <div
        className="flex flex-col"
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') {
            e.preventDefault();
            setActiveIndex((i) => (entries.length === 0 ? 0 : (i + 1) % entries.length));
          } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setActiveIndex((i) =>
              entries.length === 0 ? 0 : (i - 1 + entries.length) % entries.length,
            );
          } else if (e.key === 'Enter' && entries[clampedIndex]) {
            e.preventDefault();
            entries[clampedIndex].run();
          }
        }}
      >
        <div className="flex items-center gap-2 border-b border-edge bg-panel2/40 px-3.5 py-2.5">
          <SearchIcon className="size-4 shrink-0 text-ink3" aria-hidden="true" />
          <input
            type="search"
            autoFocus
            autoComplete="off"
            aria-label="Search POS commands, parked carts, or products"
            placeholder="Type a command, parked customer, SKU, or product name…"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActiveIndex(0);
            }}
            className={cn(
              chromeText.sm,
              'min-w-0 flex-1 bg-transparent text-ink outline-none placeholder:text-ink3',
            )}
          />
          <kbd
            className={cn(
              chromeText.xs,
              'rounded border border-edge bg-panel px-1.5 py-0.5 font-mono text-ink3',
            )}
          >
            Esc
          </kbd>
        </div>
        <div className="pos-scroll max-h-80 overflow-y-auto p-1.5">
          {entries.length === 0 ? (
            <p className={cn(chromeText.xs, 'm-0 py-6 text-center text-ink3')}>
              No matching commands or products for “{query}”.
            </p>
          ) : (
            <ul
              role="listbox"
              aria-label="Matching commands"
              className="m-0 flex list-none flex-col gap-0.5 p-0"
            >
              {entries.map((entry, index) => {
                const active = index === clampedIndex;
                return (
                  <li key={entry.key} role="option" aria-selected={active}>
                    <button
                      tabIndex={0}
                      type="button"
                      onMouseEnter={() => setActiveIndex(index)}
                      onClick={entry.run}
                      className={cn(
                        focusRing,
                        'flex min-h-9 w-full items-center gap-2.5 rounded-[var(--radius)] px-2.5 py-1.5 text-start transition-colors',
                        active ? 'bg-[var(--eh-soft)] text-ink' : 'text-ink2 hover:bg-panel2',
                      )}
                    >
                      <span className="shrink-0 text-ink3" aria-hidden="true">
                        {entry.icon}
                      </span>
                      <span
                        className={cn(
                          chromeText.xs,
                          'min-w-0 flex-1 truncate font-medium text-ink',
                        )}
                      >
                        {entry.label}
                      </span>
                      {entry.detail && (
                        <span className={cn(chromeText.xs, 'shrink-0 tabular-nums text-ink3')}>
                          {entry.detail}
                        </span>
                      )}
                      <span
                        className={cn(
                          chromeText.xs,
                          'shrink-0 rounded bg-panel2 px-1.5 py-0.5 text-ink3',
                        )}
                      >
                        {entry.section}
                      </span>
                      {entry.shortcut && (
                        <kbd
                          className={cn(
                            chromeText.xs,
                            'shrink-0 rounded border border-edge bg-panel px-1.5 py-0.5 font-mono text-ink3',
                          )}
                        >
                          {entry.shortcut}
                        </kbd>
                      )}
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
        <div className="flex items-center justify-between border-t border-edge bg-panel2/30 px-3.5 py-2">
          <span className={cn(chromeText.xs, 'text-ink3')}>
            ↑/↓ navigate · Enter run · Type 2+ chars to search products
          </span>
          <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
            {entries.length} matches
          </span>
        </div>
      </div>
    </ErpDialog>
  );
}
