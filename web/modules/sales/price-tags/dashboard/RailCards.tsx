import { useId, useState, type DragEvent, type RefObject } from 'react';
import {
  AlertCircleIcon,
  AlertTriangleIcon,
  BadgePercentIcon,
  BookmarkPlusIcon,
  CalendarClockIcon,
  CheckIcon,
  ChevronDownIcon,
  FileImageIcon,
  FileJsonIcon,
  FlipHorizontal2Icon,
  FolderKanbanIcon,
  ImagesIcon,
  LanguagesIcon,
  LayersIcon,
  LayoutTemplateIcon,
  PackageIcon,
  PaletteIcon,
  ReceiptIcon,
  ReplaceIcon,
  ShieldCheckIcon,
  UploadIcon,
} from 'lucide-react';
import { countOf, formatCount } from '@erp/kit/format';
import type { ProjectSettings } from '../lib/types';
import { DEFAULT_BRAND_PALETTE, contrastRatio } from '../lib/brandKit';
import { storageNote } from '../lib/storage';
import {
  STORAGE_BUDGET_BYTES,
  formatBytes,
  hasBrandKit,
  hasDraggedFiles,
  type WorkspaceSummary,
} from './dashboardData';
import type { ImportResult } from './importProject';

/* ------------------------------------------------------------ workspace */

export function WorkspaceOverview({ summary }: { summary: WorkspaceSummary }) {
  const labelId = useId();
  const pct = Math.round(summary.usageRatio * 100);
  // A full origin still reads fine, so the projects below are real — say so,
  // rather than leaving the meter to imply everything is well.
  const unwritable = !summary.writable;
  const stats = [
    { label: 'Projects', value: summary.projects, icon: FolderKanbanIcon },
    { label: 'Designs', value: summary.designs, icon: LayoutTemplateIcon },
    { label: 'Products', value: summary.products, icon: PackageIcon },
    { label: 'Saved templates', value: summary.templates, icon: BookmarkPlusIcon },
  ];
  return (
    <section className="dash-card dash-o-workspace" aria-labelledby="dash-workspace-title">
      <div className="dash-card__header">
        <h2 id="dash-workspace-title" className="dash-card__title">
          Workspace
        </h2>
        <span className="dash-card__hint">This browser</span>
      </div>
      <dl className="dash-stats">
        {stats.map(({ label, value, icon: Icon }) => (
          <div key={label} className="dash-stat">
            <dt>
              <Icon size={13} strokeWidth={2} aria-hidden="true" />
              {label}
            </dt>
            <dd>{formatCount(value)}</dd>
          </div>
        ))}
      </dl>
      <div className={`dash-storage is-${summary.usageLevel}`}>
        <div className="dash-storage__row">
          <span id={labelId}>Storage used</span>
          <span className="dash-storage__value">
            {formatBytes(summary.usageBytes)} of ~{formatBytes(STORAGE_BUDGET_BYTES)}
          </span>
        </div>
        <div
          className="dash-storage__meter"
          role="meter"
          aria-labelledby={labelId}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={pct}
          aria-valuetext={`${pct}% of the browser's storage used`}
        >
          <span
            className="dash-storage__fill"
            style={{
              width: `${Math.max(pct, summary.usageBytes > 0 ? 2 : 0)}%`,
            }}
          />
        </div>
        {unwritable ? (
          <p className="dash-storage__note" role="alert">
            <AlertTriangleIcon size={13} strokeWidth={2.2} aria-hidden="true" />
            {summary.projects > 0
              ? 'Browser storage is full. Your saved projects are safe and still open, but changes can’t be saved until you free up space — export a project as a file, then delete it here.'
              : 'This browser can’t save right now — its storage is full or blocked. You can still design and export your work as a file, but nothing is kept after you close the tab.'}
          </p>
        ) : (
          <p className="dash-storage__note">
            {summary.usageLevel === 'ok' ? null : (
              <AlertTriangleIcon size={13} strokeWidth={2.2} aria-hidden="true" />
            )}
            {storageNote(summary.usageLevel)}
          </p>
        )}
      </div>
    </section>
  );
}

/* ------------------------------------------------------------ brand kit */

const SWATCHES = [
  { key: 'primary', label: 'Primary' },
  { key: 'secondary', label: 'Ink' },
  { key: 'accent', label: 'Offer' },
] as const;

export function BrandKitCard({ settings, onEdit }: { settings: ProjectSettings; onEdit(): void }) {
  const configured = hasBrandKit(settings);
  const colors = settings.brandColors ?? DEFAULT_BRAND_PALETTE;
  const storeName = (settings.storeName ?? '').trim();
  const monogramInk = contrastRatio('#ffffff', colors.primary) >= 3 ? '#ffffff' : colors.secondary;

  return (
    <section className="dash-card dash-brand dash-o-brand" aria-labelledby="dash-brand-title">
      <div className="dash-card__header">
        <h2 id="dash-brand-title" className="dash-card__title">
          Brand kit
        </h2>
        {configured ? (
          <span className="dash-pill dash-pill--ok">
            <CheckIcon size={11} strokeWidth={3} aria-hidden="true" />
            Set up
          </span>
        ) : (
          <span className="dash-pill">Not set up</span>
        )}
      </div>
      <div className="dash-brand__identity">
        {settings.storeLogo ? (
          <img
            className="dash-brand__logo"
            src={settings.storeLogo}
            alt={storeName ? `${storeName} logo` : 'Store logo'}
          />
        ) : (
          <span
            className="dash-brand__monogram"
            style={{ background: colors.primary, color: monogramInk }}
            aria-hidden="true"
          >
            {(storeName.charAt(0) || 'P').toUpperCase()}
          </span>
        )}
        <span className="dash-brand__text">
          <strong className={storeName ? undefined : 'is-placeholder'} dir="auto">
            {storeName || 'Your store name'}
          </strong>
          <span>
            {configured
              ? 'Templates pick these up when you apply them.'
              : 'Add your name, logo and colours once — every template picks them up.'}
          </span>
        </span>
      </div>
      <ul className="dash-brand__swatches" role="list">
        {SWATCHES.map(({ key, label }) => (
          <li key={key} className="dash-brand__swatch">
            <span
              className="dash-brand__chip"
              style={{ background: colors[key] }}
              aria-hidden="true"
            />
            <span className="dash-brand__swatch-label">{label}</span>
            <span className="dash-brand__hex">{colors[key].toUpperCase()}</span>
          </li>
        ))}
      </ul>
      <button tabIndex={0} type="button" className="button button--small" onClick={onEdit}>
        <PaletteIcon size={14} strokeWidth={2} aria-hidden="true" />
        Edit brand kit
      </button>
    </section>
  );
}

/* --------------------------------------------------------------- import */

export function ImportProjectCard({
  inputRef,
  onFile,
}: {
  inputRef: RefObject<HTMLInputElement | null>;
  onFile(file: File): Promise<ImportResult>;
}) {
  const [dragging, setDragging] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handle = async (file: File | undefined) => {
    if (!file || busy) return;
    setBusy(true);
    setError(null);
    try {
      const result = await onFile(file);
      if (!result.ok && result.error) setError(result.error);
    } catch {
      // Opening navigates, and a browser can rate-limit that; without this the
      // card would stay disabled at "Opening…" with nothing to show for it.
      setError("Couldn't open that project. Try again, or reload the page.");
    } finally {
      setBusy(false);
    }
  };

  const hasFiles = (event: DragEvent) => hasDraggedFiles(event.dataTransfer);

  return (
    <section
      className={`dash-drop dash-o-import${dragging ? ' is-dragging' : ''}`}
      aria-labelledby="dash-import-title"
      onDragEnter={(event) => {
        if (!hasFiles(event)) return;
        event.preventDefault();
        setDragging(true);
      }}
      onDragOver={(event) => {
        if (!hasFiles(event)) return;
        event.preventDefault();
        event.dataTransfer.dropEffect = 'copy';
      }}
      onDragLeave={(event) => {
        const next = event.relatedTarget as Node | null;
        if (!next || !event.currentTarget.contains(next)) setDragging(false);
      }}
      onDrop={(event) => {
        event.preventDefault();
        setDragging(false);
        void handle(event.dataTransfer.files[0]);
      }}
    >
      <span className="dash-drop__icon" aria-hidden="true">
        <FileJsonIcon size={20} strokeWidth={1.8} />
      </span>
      <h2 id="dash-import-title" className="dash-card__title">
        {dragging ? 'Drop to open' : 'Import a project file'}
      </h2>
      <p className="dash-drop__copy">
        Drop a <code>.json</code> project exported from PriceTag, or choose one. It opens in the
        studio.
      </p>
      <button
        tabIndex={busy ? -1 : 0}
        type="button"
        className="button button--small"
        disabled={busy}
        onClick={() => inputRef.current?.click()}
      >
        <UploadIcon size={14} strokeWidth={2} aria-hidden="true" />
        {busy ? 'Opening…' : 'Choose file'}
      </button>
      <input
        ref={inputRef}
        type="file"
        accept=".json,application/json"
        hidden
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = '';
          void handle(file);
        }}
      />
      {error ? (
        <p className="dash-drop__error" role="alert">
          <AlertCircleIcon size={14} strokeWidth={2.2} aria-hidden="true" />
          {error}
        </p>
      ) : null}
    </section>
  );
}

/* ------------------------------------------------------------ what's new */

/** The latest pass: the retail production features, most visible first. */
const HIGHLIGHTS = [
  {
    icon: BadgePercentIcon,
    title: 'Adjust prices in bulk',
    copy: 'Raise, lower or mark down a whole selection in one undo step.',
  },
  {
    icon: ImagesIcon,
    title: 'Match product photos',
    copy: 'Drop a batch of shots; barcode, SKU or name finds each product.',
  },
  {
    icon: ShieldCheckIcon,
    title: 'Campaign preflight',
    copy: '17 checks for prices, barcodes, expired offers and Arabic text.',
  },
  {
    icon: LanguagesIcon,
    title: 'Bilingual badges',
    copy: 'HALAL, NEW, Ramadan and Eid blocks in English, Arabic or both.',
  },
  {
    icon: LayersIcon,
    title: 'Layers panel',
    copy: 'Rename, lock, hide and reorder elements from one list.',
  },
  {
    icon: ReplaceIcon,
    title: 'Find and replace',
    copy: 'Change wording in one design or across every design.',
  },
  {
    icon: FlipHorizontal2Icon,
    title: 'Mirror layout (RTL)',
    copy: 'Flip a design for Arabic copy; photos and codes stay unflipped.',
  },
  {
    icon: ReceiptIcon,
    title: 'VAT and Gulf currencies',
    copy: 'VAT notes and pre-VAT prices, plus QAR, BHD and OMR.',
  },
  {
    icon: CalendarClockIcon,
    title: 'Offer dates',
    copy: 'Valid-from, valid-until and days-left tokens, Hijri included.',
  },
  {
    icon: FileImageIcon,
    title: 'JPEG and WebP export',
    copy: 'Lighter files for web and social, with a quality slider.',
  },
];

const COLLAPSED_COUNT = 6;

export function WhatsNew({ expanded, onToggle }: { expanded: boolean; onToggle(): void }) {
  const listId = useId();
  const items = expanded ? HIGHLIGHTS : HIGHLIGHTS.slice(0, COLLAPSED_COUNT);
  return (
    <section className="dash-section dash-news dash-o-news" aria-labelledby="dash-news-title">
      <div className="dash-section__header">
        <div className="dash-section__heading dash-section__heading--stack">
          <h2 id="dash-news-title" className="dash-section__title">
            What’s new
          </h2>
          <p className="dash-section__sub">
            Faster pricing, photo matching, Arabic layouts and pre-print checks.
          </p>
        </div>
        <span className="dash-pill dash-pill--new">{countOf(HIGHLIGHTS.length, 'update')}</span>
      </div>
      <div className="dash-news__panel">
        <ul id={listId} className="dash-news__list" role="list">
          {items.map(({ icon: Icon, title, copy }) => (
            <li key={title} className="dash-news__item">
              <span className="dash-news__icon" aria-hidden="true">
                <Icon size={15} strokeWidth={1.9} />
              </span>
              <span className="dash-news__text">
                <strong>{title}</strong>
                <span>{copy}</span>
              </span>
            </li>
          ))}
        </ul>
        <button
          tabIndex={0}
          type="button"
          className="dash-more__button"
          aria-expanded={expanded}
          aria-controls={listId}
          onClick={onToggle}
        >
          {expanded ? 'Show fewer' : `Show all ${HIGHLIGHTS.length} updates`}
          <ChevronDownIcon
            size={15}
            strokeWidth={2}
            aria-hidden="true"
            className={expanded ? 'is-flipped' : undefined}
          />
        </button>
      </div>
    </section>
  );
}
