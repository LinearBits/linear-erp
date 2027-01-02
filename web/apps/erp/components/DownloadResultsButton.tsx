import { useEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from 'react';
import {
  ChevronDownIcon,
  DownloadIcon,
  FileCode2Icon,
  FileSpreadsheetIcon,
  FileTextIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export type ExportFormat = 'csv' | 'json' | 'tsv' | 'xlsx';

const FORMAT_META: Readonly<
  Record<
    ExportFormat,
    { readonly label: string; readonly hint: string; readonly icon: typeof FileTextIcon }
  >
> = {
  csv: { label: 'CSV (.csv)', hint: 'Spreadsheet compatible', icon: FileSpreadsheetIcon },
  xlsx: { label: 'Excel (.xlsx)', hint: 'Formatted workbook', icon: FileSpreadsheetIcon },
  json: { label: 'JSON (.json)', hint: 'Structured records', icon: FileCode2Icon },
  tsv: { label: 'TSV (.tsv)', hint: 'Tab-separated values', icon: FileTextIcon },
};

const FORMATS: readonly ExportFormat[] = ['csv', 'xlsx', 'json', 'tsv'];

export interface DownloadResultsButtonProps {
  readonly title: string;
  readonly disabled?: boolean | undefined;
  readonly busy?: boolean | undefined;
  readonly onExport: (format: ExportFormat) => void | Promise<void>;
}

/**
 * Split multi-format export control: one-click CSV on the primary half plus a
 * keyboard-accessible dropdown for CSV, JSON, and TSV (ported from archived
 * linear-erp Supabase `DownloadResultsButton`, G17 / SP-33 / SP-34).
 */
export function DownloadResultsButton({
  title,
  disabled = false,
  busy = false,
  onExport,
}: DownloadResultsButtonProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return undefined;
    menuRef.current?.querySelector<HTMLButtonElement>('[role="menuitem"]')?.focus();
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    const onPointerDown = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    window.addEventListener('pointerdown', onPointerDown, true);
    return () => {
      window.removeEventListener('keydown', onKeyDown, true);
      window.removeEventListener('pointerdown', onPointerDown, true);
    };
  }, [open]);

  const onMenuKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const items = menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]');
    if (!items || items.length === 0) return;
    const list = Array.from(items);
    const current = list.indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === 'Tab') {
      setOpen(false);
    } else if (event.key === 'ArrowDown') {
      event.preventDefault();
      list[(current + 1) % list.length]?.focus();
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      list[(current - 1 + list.length) % list.length]?.focus();
    } else if (event.key === 'Home') {
      event.preventDefault();
      list[0]?.focus();
    } else if (event.key === 'End') {
      event.preventDefault();
      list[list.length - 1]?.focus();
    }
  };

  const lower = title.toLowerCase();

  return (
    <div
      ref={rootRef}
      data-testid="download-results-button"
      className="erp-list-download relative inline-flex items-center"
    >
      <button
        tabIndex={disabled || busy ? -1 : 0}
        type="button"
        title="Export the filtered list as CSV"
        aria-label={`Export ${lower} as CSV`}
        disabled={disabled || busy}
        onClick={() => void onExport('csv')}
        className="erp-tool inline-flex h-7 items-center gap-1 rounded-s-[calc(var(--radius)-2px)] border border-transparent bg-panel/80 ps-2 pe-1.5 text-[12px] font-medium text-ink2 hover:border-edge hover:text-ink focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none disabled:opacity-50 pointer-coarse:h-11"
      >
        <DownloadIcon aria-hidden="true" className="size-3.5" />
        <span className="max-sm:sr-only">{busy ? 'Exporting…' : 'CSV'}</span>
      </button>
      <button
        tabIndex={disabled || busy ? -1 : 0}
        ref={triggerRef}
        type="button"
        title="More export formats (CSV, JSON, TSV)"
        aria-label={`More export formats for ${lower}`}
        aria-haspopup="menu"
        aria-expanded={open}
        disabled={disabled || busy}
        onClick={() => setOpen((v) => !v)}
        className="erp-tool inline-flex h-7 items-center justify-center rounded-e-[calc(var(--radius)-2px)] border border-s-edge/60 border-transparent bg-panel/80 px-1 text-ink3 hover:border-edge hover:text-ink focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none disabled:opacity-50 pointer-coarse:h-11"
      >
        <ChevronDownIcon aria-hidden="true" className="size-3" />
      </button>

      {open && (
        <div
          ref={menuRef}
          role="menu"
          aria-label="Export format"
          onKeyDown={onMenuKeyDown}
          className="absolute end-0 top-full z-30 mt-1 w-48 rounded-[var(--radius)] border border-edge bg-panel p-1 shadow-lg"
        >
          {FORMATS.map((fmt) => {
            const meta = FORMAT_META[fmt];
            const Icon = meta.icon;
            return (
              <button
                tabIndex={0}
                key={fmt}
                type="button"
                role="menuitem"
                onClick={() => {
                  setOpen(false);
                  triggerRef.current?.focus();
                  void onExport(fmt);
                }}
                className={cn(
                  focusRing,
                  'flex w-full items-start gap-2 rounded-[calc(var(--radius)-2px)] px-2 py-1.5 text-start hover:bg-panel2',
                )}
              >
                <Icon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-ink3" />
                <span className="min-w-0">
                  <span className={cn(chromeText.xs, 'block font-medium text-ink')}>
                    {meta.label}
                  </span>
                  <span className="block text-[12px] text-ink3">{meta.hint}</span>
                </span>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
