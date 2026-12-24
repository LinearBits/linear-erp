import type { ReactNode } from 'react';
import {
  CircleCheckIcon,
  LayoutGridIcon,
  ListIcon,
  PackageIcon,
  TagIcon,
  TagsIcon,
  TriangleAlertIcon,
} from 'lucide-react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { SearchField } from '@erp/components/HubParts';
import { ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { StudioStatBar } from '@erp/components/StudioStatBar';
import {
  CATALOG_SORTS,
  CATALOG_STATUSES,
  PRODUCT_TYPES,
  type CatalogSort,
  type CatalogStatus,
} from '../lib/product';

export const CATALOG_VIEWS = ['grid', 'list'] as const;
export type CatalogFilter = 'status' | 'category' | 'type' | 'sort';
type CatalogView = (typeof CATALOG_VIEWS)[number];
const VIEW_OPTIONS = [
  { value: 'grid', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
] as const;

/** A count tile's figure, or a dash while it is unknown (not loaded, or failed). */
const figure = (value: number | undefined) => (value === undefined ? '—' : formatCount(value));

/** The catalog's headline counts as a compact Supabase-Studio hairline strip. */
export function CatalogSummary({
  total,
  active,
  categories,
  low,
  showStock,
}: {
  readonly total: ErpResource<number>;
  readonly active: ErpResource<number>;
  readonly categories: ErpResource<number>;
  readonly low: ErpResource<{ readonly count?: number }>;
  readonly showStock: boolean;
}) {
  if (total.data === undefined && !total.error) {
    return <KpiStripSkeleton count={4} />;
  }
  const inactiveCount =
    total.data !== undefined && active.data !== undefined
      ? Math.max(0, total.data - active.data)
      : undefined;
  const lowCount = num(low.data?.count);
  return (
    <StudioStatBar
      label="Catalog summary"
      items={[
        { id: 'products', label: 'Products', value: figure(total.data), icon: PackageIcon },
        {
          id: 'active',
          label: 'Active',
          value: figure(active.data),
          hint: inactiveCount !== undefined ? `${formatCount(inactiveCount)} off` : undefined,
          tone: 'good',
          icon: CircleCheckIcon,
        },
        {
          id: 'categories',
          label: 'Categories',
          value: figure(categories.data),
          icon: TagsIcon,
        },
        showStock
          ? {
              id: 'low',
              label: 'Low or out',
              value: low.data ? formatCount(lowCount) : '—',
              hint: lowCount > 0 ? 'Reorder' : 'Healthy',
              tone: lowCount > 0 ? 'warn' : 'good',
              icon: TriangleAlertIcon,
            }
          : { id: 'on-sale', label: 'On sale', value: figure(active.data), icon: TagIcon },
      ]}
    />
  );
}

/** Search, status, category and type on the start; sort, pictures, the view and New on the end. */
export function CatalogToolbar({
  text,
  onText,
  status,
  category,
  type,
  sort,
  categories,
  view,
  onView,
  showPictures,
  onShowPictures,
  onFilter,
  newButton,
}: {
  readonly text: string;
  readonly onText: (text: string) => void;
  readonly status: CatalogStatus;
  readonly category: string;
  readonly type: string;
  readonly sort: CatalogSort;
  readonly categories: readonly ErpRecord[];
  readonly view: CatalogView;
  readonly onView: (view: CatalogView) => void;
  readonly showPictures: boolean;
  readonly onShowPictures: (on: boolean) => void;
  /** Sets a URL filter; an empty value removes it. */
  readonly onFilter: (filter: CatalogFilter, value: string) => void;
  /** The page's create button; absent when the viewer may not create. */
  readonly newButton?: ReactNode;
}) {
  return (
    <ErpToolbar
      label="Find products"
      sticky
      start={
        <>
          <SearchField
            value={text}
            onChange={onText}
            label="Search products"
            placeholder="Name, SKU or barcode"
            className="flex-1 basis-56 sm:max-w-72"
            slashFocus
          />
          <Segments
            label="Status"
            options={CATALOG_STATUSES}
            value={status}
            onChange={(next) => onFilter('status', next)}
          />
          <label className="flex items-center gap-1">
            <TagsIcon aria-hidden="true" className="size-3.5 text-ink3" />
            <span className="sr-only">Category</span>
            <select
              className={cn(INPUT_CLS, 'w-auto max-w-48')}
              value={category}
              onChange={(e) => onFilter('category', e.target.value)}
            >
              <option value="">All categories</option>
              {categories.map((c) => (
                <option key={String(c.id)} value={String(c.id)}>
                  {str(c['name']) || 'Category'}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span className="sr-only">Type</span>
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              value={type}
              onChange={(e) => onFilter('type', e.target.value)}
            >
              <option value="">All types</option>
              {PRODUCT_TYPES.map((t) => (
                <option key={t.value} value={t.value}>
                  {t.label}
                </option>
              ))}
            </select>
          </label>
        </>
      }
      end={
        <>
          <label className="flex items-center gap-1">
            <span className={cn(chromeText.xs, 'text-ink3')}>Sort</span>
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              value={sort}
              onChange={(e) => onFilter('sort', e.target.value === 'name' ? '' : e.target.value)}
            >
              {CATALOG_SORTS.map((s) => (
                <option key={s.value} value={s.value}>
                  {s.label}
                </option>
              ))}
            </select>
          </label>
          {view === 'grid' && (
            <ErpSwitch label="Pictures" checked={showPictures} onChange={onShowPictures} />
          )}
          <ViewToggle
            label="Show products as"
            options={VIEW_OPTIONS}
            value={view}
            onChange={onView}
          />
          {newButton}
        </>
      }
    />
  );
}
