import {
  useCallback,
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
import { ExternalLink, Eye } from 'lucide-react';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { CopyableIdPill } from './DetailRow';

const MAX_CACHE = 100;
const POPOVER_W = 256;
const POPOVER_EST_H = 220;
const VIEWPORT_PAD = 12;
const peekCache = new Map<string, ErpRecord>();

const TITLE_KEYS = ['name', 'title', 'full_name', 'display_name', 'number', 'code', 'sku', 'email'] as const;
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

function pickSummaryFields(record: ErpRecord): readonly (readonly [string, string])[] {
  const out: (readonly [string, string])[] = [];
  for (const key of SUMMARY_KEYS) {
    const val = record[key];
    if (val === undefined || val === null || val === '') continue;
    if (typeof val === 'string' || typeof val === 'number' || typeof val === 'boolean') {
      out.push([humanize(key), String(val)]);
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
  /** Optional custom loader (defaults to lazy `getEntity` call with session cache). */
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
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [popoverStyle, setPopoverStyle] = useState<CSSProperties>(() => ({
    position: 'fixed',
    top: VIEWPORT_PAD,
    left: VIEWPORT_PAD,
    zIndex: 80,
  }));
  const [record, setRecord] = useState<ErpRecord | null>(() => {
    const key = `${entity}:${recordId}`;
    return peekCache.get(key) ?? null;
  });
  const rootRef = useRef<HTMLSpanElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const popoverId = useId();
  const cacheKey = `${entity}:${recordId}`;

  const fetchPreview = useCallback(async () => {
    const cached = peekCache.get(cacheKey);
    if (cached) {
      setRecord(cached);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      let data: ErpRecord | null = null;
      if (loadRecord) {
        data = await loadRecord(entity, recordId);
      } else {
        const client = await import('@erp-platform/api/client');
        if (typeof client.getEntity === 'function') {
          data = await client.getEntity(entity, recordId);
        }
      }
      if (data) {
        if (peekCache.size >= MAX_CACHE) {
          const first = peekCache.keys().next().value;
          if (first) peekCache.delete(first);
        }
        peekCache.set(cacheKey, data);
        setRecord(data);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load preview.');
    } finally {
      setLoading(false);
    }
  }, [cacheKey, entity, recordId, loadRecord]);

  // Reset loaded preview if recordId changes while open (SP-07).
  useEffect(() => {
    if (!open) return;
    setRecord(peekCache.get(cacheKey) ?? null);
    void fetchPreview();
  }, [cacheKey, open, fetchPreview]);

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

  const summary = record ? pickSummaryFields(record) : [];

  const popoverNode = open ? (
    <div
      ref={popoverRef}
      id={popoverId}
      role="dialog"
      aria-label={`${label} preview`}
      style={popoverStyle}
      className="rounded-[var(--radius)] border border-edge bg-panel p-3 shadow-xl"
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="text-[11px] font-semibold tracking-wide text-ink3 uppercase">{label}</p>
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
        <div className="mt-2.5 flex flex-col gap-1.5" aria-busy="true">
          <Skeleton className="h-3.5 w-full" />
          <Skeleton className="h-3.5 w-3/4" />
        </div>
      ) : error ? (
        <p className={cn(chromeText.xs, 'mt-2 text-bad')}>{error}</p>
      ) : summary.length > 0 ? (
        <dl className="mt-2.5 flex flex-col gap-1 border-t border-edge/60 pt-2">
          {summary.map(([k, v]) => (
            <div key={k} className="flex items-baseline justify-between gap-2 text-xs">
              <dt className="shrink-0 text-ink3">{k}</dt>
              <dd className="m-0 truncate font-medium text-ink">{v}</dd>
            </div>
          ))}
        </dl>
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
          <ExternalLink aria-hidden="true" className="size-3" />
          Open full record
        </Link>
      )}
    </div>
  ) : null;

  return (
    <span ref={rootRef} className="relative inline-flex max-w-full items-center gap-1">
      <span className="min-w-0 truncate">{children}</span>
      <button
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
          'inline-flex size-5 shrink-0 items-center justify-center rounded text-ink3 hover:bg-panel2 hover:text-ink',
        )}
      >
        <Eye aria-hidden="true" className="size-3" />
      </button>

      {popoverNode && (typeof document !== 'undefined' ? createPortal(popoverNode, document.body) : popoverNode)}
    </span>
  );
}
