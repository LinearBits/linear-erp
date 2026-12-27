import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import { ExternalLinkIcon, EyeIcon } from 'lucide-react';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { useReviewResource } from './useReviewResource';
import { CopyableIdPill } from './DetailRow';

const POPOVER_W = 256;
const POPOVER_EST_H = 220;
const VIEWPORT_PAD = 12;

/**
 * The read cache key of a record's preview. Previews live in the ERP read
 * cache: scoped to the account, session, workspace and company, re-read
 * after a minute, and, as a `refs:` read, re-read whenever a write
 * invalidates any cached read.
 */
export function peekResourceKey(entity: string, recordId: string): string {
  return `refs:peek:${entity}:${recordId}`;
}

const TITLE_KEYS = [
  'name',
  'title',
  'full_name',
  'display_name',
  'number',
  'code',
  'sku',
  'email',
] as const;
const SUMMARY_KEYS = [
  'status',
  'code',
  'sku',
  'email',
  'phone',
  'city',
  'type',
  'category',
  'currency',
  'total',
] as const;

/** Codes in words and amounts as money; anything else as it is stored. */
function summaryText(key: string, val: string | number | boolean, currency: unknown): string {
  if (typeof val === 'boolean') return val ? 'Yes' : 'No';
  if (key === 'total' && Number.isFinite(Number(val))) {
    return typeof currency === 'string' && currency
      ? formatMoney(Number(val), currency)
      : formatQuantity(Number(val));
  }
  if (typeof val === 'string' && (key === 'status' || key === 'type')) return humanize(val);
  return String(val);
}

function pickSummaryFields(record: ErpRecord): readonly (readonly [string, string])[] {
  const out: (readonly [string, string])[] = [];
  for (const key of SUMMARY_KEYS) {
    const val = record[key];
    if (val === undefined || val === null || val === '') continue;
    if (typeof val === 'string' || typeof val === 'number' || typeof val === 'boolean') {
      out.push([humanize(key), summaryText(key, val, record['currency'])]);
    }
    if (out.length >= 4) break;
  }
  return out;
}

function pickTitle(record: ErpRecord, fallback: string): string {
  for (const key of TITLE_KEYS) {
    const val = record[key];
    if (typeof val === 'string' && val.trim()) return val.trim();
  }
  return fallback;
}

function computePopoverStyle(anchor: HTMLElement | null): CSSProperties {
  if (!anchor || typeof window === 'undefined') {
    return { position: 'fixed', top: VIEWPORT_PAD, left: VIEWPORT_PAD, zIndex: 80 };
  }
  const rect = anchor.getBoundingClientRect();
  const vw = window.innerWidth || 1024;
  const vh = window.innerHeight || 768;
  const width = Math.min(POPOVER_W, Math.max(180, vw - VIEWPORT_PAD * 2));
  const left = Math.min(
    Math.max(VIEWPORT_PAD, rect.left),
    Math.max(VIEWPORT_PAD, vw - width - VIEWPORT_PAD),
  );
  const spaceBelow = vh - rect.bottom;
  const spaceAbove = rect.top;
  const flipUp = spaceBelow < POPOVER_EST_H && spaceAbove > spaceBelow;
  if (flipUp) {
    return {
      position: 'fixed',
      bottom: Math.max(VIEWPORT_PAD, vh - rect.top + 6),
      left,
      width,
      zIndex: 80,
    };
  }
  return {
    position: 'fixed',
    top: Math.max(VIEWPORT_PAD, rect.bottom + 6),
    left,
    width,
    zIndex: 80,
  };
}

export interface ReferenceRecordPeekProps {
  readonly entity: string;
  readonly recordId: string;
  readonly label: string;
  readonly href?: string | undefined;
  readonly children: ReactNode;
  /** Optional custom loader (defaults to a lazy `getEntity` read through the ERP read cache). */
  readonly loadRecord?: ((entity: string, id: string) => Promise<ErpRecord | null>) | undefined;
}

/**
 * Interactive foreign-key record peek popover (ported from archived linear-erp
 * Supabase `ReferenceRecordPeek`, T10-T12 / SP-07). Portaled to `document.body`
 * with viewport-aware flip so scrollable sheets/sticky footers never clip it,
 * and captures Escape so dismissing the peek never dismisses the parent sheet.
 */
export function ReferenceRecordPeek({
  entity,
  recordId,
  label,
  href,
  children,
  loadRecord,
}: ReferenceRecordPeekProps) {
  const [open, setOpen] = useState(false);
  const [popoverStyle, setPopoverStyle] = useState<CSSProperties>(() => ({
    position: 'fixed',
    top: VIEWPORT_PAD,
    left: VIEWPORT_PAD,
    zIndex: 80,
  }));
  const preview = useReviewResource<ErpRecord | null>(
    open ? peekResourceKey(entity, recordId) : null,
    async (signal) => {
      if (loadRecord) return loadRecord(entity, recordId);
      const client = await import('@erp-platform/api/client');
      return client.getEntity(entity, recordId, signal);
    },
  );
  const record = preview.data ?? null;
  const loading = preview.loading && !record;
  const error = record ? null : preview.error;
  const rootRef = useRef<HTMLSpanElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const popoverId = useId();

  useLayoutEffect(() => {
    if (!open) return undefined;
    const syncPosition = () => setPopoverStyle(computePopoverStyle(triggerRef.current));
    syncPosition();
    window.addEventListener('resize', syncPosition);
    window.addEventListener('scroll', syncPosition, { capture: true, passive: true });
    return () => {
      window.removeEventListener('resize', syncPosition);
      window.removeEventListener('scroll', syncPosition, true);
    };
  }, [open]);

  useEffect(() => {
    if (!open) return undefined;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        event.stopImmediatePropagation();
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target as Node;
      if (rootRef.current?.contains(target) || popoverRef.current?.contains(target)) {
        return;
      }
      setOpen(false);
    };
    window.addEventListener('keydown', onKeyDown, true);
    window.addEventListener('pointerdown', onPointerDown, true);
    return () => {
      window.removeEventListener('keydown', onKeyDown, true);
      window.removeEventListener('pointerdown', onPointerDown, true);
    };
  }, [open]);

  // The popover sits at the end of the page, so Tab from its button would never reach it.
  useEffect(() => {
    if (open) popoverRef.current?.focus({ preventScroll: true });
  }, [open]);

  const summary = record ? pickSummaryFields(record) : [];

  const popoverNode = open ? (
    <div
      ref={popoverRef}
      id={popoverId}
      role="dialog"
      tabIndex={-1}
      aria-label={`${label} preview`}
      style={popoverStyle}
      className="rounded-[var(--radius)] border border-border-overlay bg-overlay p-3 shadow-theme-lg"
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="heading-meta text-foreground-lighter">{label}</p>
          {record && (
            <p className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>
              {pickTitle(record, recordId)}
            </p>
          )}
        </div>
      </div>
      <div className="mt-1.5">
        <CopyableIdPill id={recordId} label="ID" />
      </div>

      {loading ? (
        <div
          className="mt-2.5 flex flex-col gap-1.5"
          role="status"
          aria-label={`Loading ${label}`}
          aria-busy="true"
        >
          <Skeleton className="h-3.5 w-full" />
          <Skeleton className="h-3.5 w-3/4" />
        </div>
      ) : error ? (
        <div className="mt-2">
          <p role="alert" className={cn(chromeText.xs, 'break-words text-bad')}>
            {error}
          </p>
          <button
            tabIndex={0}
            type="button"
            className={cn(
              chromeText.xs,
              focusRing,
              'mt-1 min-h-8 rounded border border-border-control bg-control px-2 text-ink hover:border-border-control-hover hover:bg-surface-100',
            )}
            onClick={() => {
              popoverRef.current?.focus();
              preview.reload();
            }}
          >
            Try again
          </button>
        </div>
      ) : summary.length > 0 ? (
        <dl className="mt-2.5 flex flex-col gap-1 border-t border-border-muted pt-2">
          {summary.map(([k, v]) => (
            <div key={k} className="flex items-baseline justify-between gap-2 text-xs">
              <dt className="shrink-0 text-ink3">{k}</dt>
              <dd className="m-0 truncate font-medium text-ink">{v}</dd>
            </div>
          ))}
        </dl>
      ) : !record ? (
        <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>No preview available.</p>
      ) : null}

      {href && (
        <Link
          to={href}
          onClick={() => setOpen(false)}
          className={cn(
            chromeText.xs,
            focusRing,
            'mt-2.5 inline-flex items-center gap-1 font-medium text-[var(--eh-ink)] hover:underline',
          )}
        >
          <ExternalLinkIcon aria-hidden="true" className="size-3" />
          Open full record
        </Link>
      )}
    </div>
  ) : null;

  return (
    <span ref={rootRef} className="relative inline-flex max-w-full items-center gap-1">
      <span className="min-w-0 truncate">{children}</span>
      <button
        tabIndex={0}
        ref={triggerRef}
        type="button"
        aria-expanded={open}
        aria-controls={open ? popoverId : undefined}
        aria-label={`Preview ${label}`}
        title={`Quick preview ${label.toLowerCase()}`}
        onClick={(event) => {
          event.stopPropagation();
          setOpen((v) => !v);
        }}
        className={cn(
          focusRing,
          'inline-flex size-5 shrink-0 items-center justify-center rounded text-ink3 hover:bg-surface-200 hover:text-ink',
        )}
      >
        <EyeIcon aria-hidden="true" className="size-3" />
      </button>

      {popoverNode &&
        (typeof document !== 'undefined' ? createPortal(popoverNode, document.body) : popoverNode)}
    </span>
  );
}
