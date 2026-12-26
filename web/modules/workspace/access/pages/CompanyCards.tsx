import { Globe2Icon, MapPinIcon, StarIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import type { DataTableColumn } from '@erp/components/DataTable';
import { companyField as str, companyPlace, isActiveCompany } from '../lib/companies';
import type { CursorMark } from '../components/cursorMark';

export interface CompanyMarks {
  readonly isCurrent: boolean;
  readonly isDefault: boolean;
}

function CompanyBadge({
  company,
  isCurrent,
  showActive = false,
}: {
  readonly company: ErpRecord;
  readonly isCurrent: boolean;
  readonly showActive?: boolean;
}) {
  if (isCurrent) {
    return (
      <Chip tone="accent" icon={null} className="shrink-0">
        Open now
      </Chip>
    );
  }
  if (!isActiveCompany(company)) {
    return (
      <Chip tone="muted" icon={null} className="shrink-0">
        Inactive
      </Chip>
    );
  }
  return showActive ? (
    <Chip tone="good" icon={null} className="shrink-0">
      Active
    </Chip>
  ) : null;
}

function DefaultStar() {
  return (
    <StarIcon
      role="img"
      aria-label="Default company"
      className="size-3.5 shrink-0 fill-current text-warn"
    />
  );
}

/** A company as a card: initial tile, names, place, time zone and currency. */
export function CompanyCard({
  company,
  marks,
  onOpen,
  cursor,
}: {
  readonly company: ErpRecord;
  readonly marks: CompanyMarks;
  readonly onOpen: () => void;
  /** The `j`/`k` cursor's mark when it rests on this card. */
  readonly cursor?: CursorMark | undefined;
}) {
  const name = str(company, 'name');
  const place = companyPlace(company);
  const zone = str(company, 'timezone');
  const currency = str(company, 'currency');
  return (
    <button
      type="button"
      onClick={onOpen}
      tabIndex={0}
      {...cursor}
      className={cn(
        focusRing,
        RADIUS_SHELL,
        'erp-cursor-row group flex h-full w-full min-w-0 flex-col gap-2 border bg-panel p-[var(--erp-panel-pad,0.75rem)] text-start transition-colors hover:bg-panelup motion-reduce:transition-none',
        marks.isCurrent
          ? 'border-[var(--eh-line)] shadow-[inset_3px_0_0_var(--eh)] rtl:shadow-[inset_-3px_0_0_var(--eh)]'
          : 'border-edge',
      )}
    >
      <span className="flex min-w-0 items-start gap-2.5">
        <span
          aria-hidden="true"
          className={cn(
            RADIUS_CTRL,
            'grid size-9 shrink-0 place-items-center border border-border-default bg-surface-75 font-medium text-foreground',
          )}
        >
          {(name || '?').slice(0, 1).toUpperCase()}
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'flex items-center gap-1 font-semibold text-ink')}>
            <span className="truncate">{name || 'Unnamed company'}</span>
            {marks.isDefault && <DefaultStar />}
          </span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            {str(company, 'legal_name') || str(company, 'code') || 'No legal name'}
          </span>
        </span>
        <CompanyBadge company={company} isCurrent={marks.isCurrent} />
      </span>
      <span className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-3 gap-y-1 text-ink2')}>
        {place && (
          <span className="inline-flex min-w-0 items-center gap-1">
            <MapPinIcon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
            <span className="truncate">{place}</span>
          </span>
        )}
        {zone && (
          <span className="inline-flex min-w-0 items-center gap-1">
            <Globe2Icon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
            <span className="truncate">{zone}</span>
          </span>
        )}
        {currency && (
          <span className="rounded-full bg-[var(--eh-soft)] px-1.5 font-semibold text-[var(--eh-ink)]">
            {currency}
          </span>
        )}
      </span>
    </button>
  );
}

/** The directory's table view: one row per company. */
export function companyTableColumns(
  marksOf: (company: ErpRecord) => CompanyMarks,
): DataTableColumn<ErpRecord>[] {
  return [
    {
      key: 'name',
      header: 'Company',
      render: (company) => (
        <span className="flex min-w-0 items-center gap-1 font-medium text-ink">
          <span className="truncate">{str(company, 'name') || 'Unnamed company'}</span>
          {marksOf(company).isDefault && <DefaultStar />}
        </span>
      ),
    },
    {
      key: 'legal',
      header: 'Legal name',
      render: (company) => str(company, 'legal_name') || str(company, 'code') || '—',
    },
    { key: 'place', header: 'Location', render: (company) => companyPlace(company) || '—' },
    { key: 'currency', header: 'Currency', render: (company) => str(company, 'currency') || '—' },
    { key: 'zone', header: 'Time zone', render: (company) => str(company, 'timezone') || '—' },
    {
      key: 'status',
      header: 'Status',
      render: (company) => (
        <CompanyBadge company={company} isCurrent={marksOf(company).isCurrent} showActive />
      ),
    },
  ];
}
