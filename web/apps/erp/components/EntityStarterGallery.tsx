import { useMemo, useState } from 'react';
import { CheckIcon, LayoutTemplateIcon, PlusIcon, SearchIcon } from 'lucide-react';
import { searchTemplates } from '@linearbits/shared/templates';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  focusRing,
  RADIUS_CTRL,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  nounInSentence,
  titleFieldOf,
  type ErpEntitySurface,
  type ErpRecord,
  type ErpStarterTemplate,
} from '@erp/kit/entity';
import { recordFacts, resolveStarterValues } from '@erp/kit/recordTemplates';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { hasStarters, useSurfaceStarters } from '@erp/hooks/useSurfaceTemplates';
import { createEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from './ErpFormError';
import { RecordTemplateFacts } from './RecordTemplateFacts';
import { Segments } from './Segments';
import { Sheet } from './Sheet';

const SEARCH_FROM = 9;
const ALL = 'all';

function normalizeMatch(value: unknown): string {
  return typeof value === 'string' ? value.trim().toLowerCase() : '';
}

function starterMatchKey(surface: ErpEntitySurface, item: ErpStarterTemplate): string {
  return item.matchField ?? titleFieldOf(surface);
}

function resolveStarterPayload(
  surface: ErpEntitySurface,
  item: ErpStarterTemplate,
  companyCurrency?: string,
): Record<string, unknown> {
  const payload: Record<string, unknown> = {
    ...surface.baseFilter,
    ...resolveStarterValues(surface, item),
  };
  if (
    companyCurrency &&
    payload['currency'] === undefined &&
    surface.fields.some((f) => f.key === 'currency' && f.required)
  ) {
    payload['currency'] = companyCurrency;
  }
  return payload;
}

function invalidateSurface(surface: ErpEntitySurface) {
  invalidateErpResources(`entity:${surface.entity}:`);
  invalidateErpResources(`entity:${surface.entity}`);
  for (const prefix of surface.invalidates ?? []) {
    invalidateErpResources(prefix);
  }
}

export function EntityStarterGrid({
  surface,
  existingRows,
  onInstalled,
}: {
  readonly surface: ErpEntitySurface;
  readonly existingRows: readonly ErpRecord[];
  readonly onInstalled?: (() => void) | undefined;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const { items: templates, loading } = useSurfaceStarters(surface);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState(ALL);
  const title = titleFieldOf(surface);

  const addedIds = useMemo(() => {
    const out = new Set<string>();
    for (const tpl of templates) {
      const key = starterMatchKey(surface, tpl);
      const target = normalizeMatch(tpl.payload[key] ?? tpl.label);
      if (!target) continue;
      if (existingRows.some((row) => normalizeMatch(row[key]) === target)) {
        out.add(tpl.id);
      }
    }
    return out;
  }, [existingRows, surface, templates]);
  const categories = useMemo(
    () => [...new Set(templates.flatMap((tpl) => tpl.category ?? []))],
    [templates],
  );
  const facts = useMemo(
    () =>
      new Map(
        templates.map((tpl) => [
          tpl.id,
          recordFacts(surface, tpl.payload, { fallbackCurrency: company?.currency }).filter(
            (fact) => fact.key !== title && fact.display !== tpl.description,
          ),
        ]),
      ),
    [company?.currency, surface, templates, title],
  );
  const shown = useMemo(() => {
    const pool = category === ALL ? templates : templates.filter((t) => t.category === category);
    const found = searchTemplates(
      pool.map((tpl) => ({ ...tpl, title: tpl.label })),
      query,
    );
    return found.flatMap(({ id }) => templates.find((tpl) => tpl.id === id) ?? []);
  }, [category, query, templates]);
  const missing = shown.filter((t) => !addedIds.has(t.id));

  const installOne = async (tpl: ErpStarterTemplate) => {
    if (busyId !== null) return;
    setBusyId(tpl.id);
    setError(null);
    try {
      await createEntity(surface.entity, resolveStarterPayload(surface, tpl, company?.currency));
      invalidateSurface(surface);
      toast.push(`Added ${tpl.label}`, 'success');
      onInstalled?.();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : `Could not add ${tpl.label}.`);
    } finally {
      setBusyId(null);
    }
  };

  const installAll = async () => {
    if (busyId !== null || missing.length === 0) return;
    setBusyId('__all__');
    setError(null);
    let createdCount = 0;
    try {
      for (const tpl of missing) {
        await createEntity(surface.entity, resolveStarterPayload(surface, tpl, company?.currency));
        createdCount += 1;
      }
      invalidateSurface(surface);
      toast.push(
        `Added ${createdCount} ${createdCount === 1 ? nounInSentence(surface.noun) : surface.title.toLowerCase()}`,
        'success',
      );
      onInstalled?.();
    } catch (err) {
      if (createdCount > 0) {
        invalidateSurface(surface);
        onInstalled?.();
      }
      const why =
        err instanceof Error && err.message
          ? err.message
          : `Could not add all starter ${surface.title.toLowerCase()}.`;
      setError(createdCount > 0 ? `Added ${createdCount}, then stopped: ${why}` : why);
    } finally {
      setBusyId(null);
    }
  };

  if (templates.length === 0) {
    return loading ? (
      <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
        Loading templates…
      </p>
    ) : null;
  }

  return (
    <div className="@container flex flex-col gap-3">
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <LayoutTemplateIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>
            Ready-made {surface.title.toLowerCase()} ({addedIds.size} of {templates.length} added)
          </span>
        </span>
        {missing.length > 1 && (
          <Btn
            size="sm"
            variant="ghost"
            icon={<PlusIcon className="size-3.5" />}
            loading={busyId === '__all__'}
            disabled={busyId !== null}
            onClick={() => void installAll()}
          >
            Add all {missing.length}
          </Btn>
        )}
      </div>
      {templates.length >= SEARCH_FROM && (
        <div className="relative max-w-xs">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
          />
          <TextInput
            type="search"
            value={query}
            className="ps-8"
            aria-label={`Search ready-made ${surface.title.toLowerCase()}`}
            placeholder="Search"
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
      )}
      {categories.length > 1 && (
        <Segments
          label="Category"
          value={category}
          options={[
            { value: ALL, label: 'All' },
            ...categories.map((value) => ({ value, label: value })),
          ]}
          onChange={setCategory}
        />
      )}
      {shown.length === 0 && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
          Nothing matches. Try another word.
        </p>
      )}
      <ul className="m-0 grid list-none grid-cols-1 gap-2 p-0 @md:grid-cols-2 @4xl:grid-cols-3">
        {shown.map((tpl) => {
          const added = addedIds.has(tpl.id);
          return (
            <li
              key={tpl.id}
              className={cn(
                'flex min-w-0 flex-col gap-1.5 rounded-[var(--radius)] border border-edge p-2.5',
                added ? 'bg-panel2/40' : 'bg-panel',
              )}
            >
              <div className="flex min-w-0 items-start justify-between gap-2.5">
                <div className={cn(chromeText.sm, 'min-w-0 font-medium text-ink')}>{tpl.label}</div>
                {added ? (
                  <Chip tone="good">
                    <CheckIcon aria-hidden="true" className="me-1 inline size-3" />
                    Added
                  </Chip>
                ) : (
                  <Btn
                    size="sm"
                    variant="quiet"
                    aria-label={`Add ${tpl.label}`}
                    icon={<PlusIcon className="size-3.5" />}
                    loading={busyId === tpl.id}
                    disabled={busyId !== null}
                    onClick={() => void installOne(tpl)}
                  >
                    Add
                  </Btn>
                )}
              </div>
              {tpl.description && (
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{tpl.description}</p>
              )}
              <RecordTemplateFacts facts={facts.get(tpl.id) ?? []} />
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** Inline starter gallery banner shown beneath an empty setup table. */
export function EntityStarterEmptyBanner({
  surface,
  existingRows,
  onReload,
}: {
  readonly surface: ErpEntitySurface;
  readonly existingRows: readonly ErpRecord[];
  readonly onReload: () => void;
}) {
  if (!hasStarters(surface)) return null;
  return (
    <section
      aria-label={`Starter ${surface.title.toLowerCase()}`}
      className="mt-3 rounded-[var(--radius)] border border-edge bg-panel2/50 p-3.5"
    >
      <EntityStarterGrid surface={surface} existingRows={existingRows} onInstalled={onReload} />
    </section>
  );
}

/** Toolbar button opening the 1-click starter gallery sheet at any time. */
export function EntityStarterToolbarButton({ surface }: { readonly surface: ErpEntitySurface }) {
  const can = useErpCan();
  const [open, setOpen] = useState(false);
  const mayCreate = surface.allowCreate !== false && can(`${surface.resource}:create`);
  const existing = useErpResource(
    open && mayCreate ? `entity:${surface.entity}:starter-check` : null,
    (signal) =>
      listEntities(surface.entity, {
        size: 200,
        ...(surface.baseFilter ? { filter: surface.baseFilter } : {}),
        signal,
      }),
  );

  if (!mayCreate || !hasStarters(surface)) return null;

  return (
    <>
      <button
        tabIndex={0}
        type="button"
        title={`Add ready-made ${surface.title.toLowerCase()}`}
        aria-label={`Templates for ${surface.title.toLowerCase()}`}
        onClick={() => setOpen(true)}
        className={cn(
          RADIUS_CTRL,
          focusRing,
          'erp-tool inline-flex h-7 items-center gap-1 border border-transparent bg-panel/80 px-2 text-[12px] font-medium text-ink2 hover:border-edge hover:text-ink pointer-coarse:h-11',
        )}
      >
        <LayoutTemplateIcon aria-hidden="true" className="size-3.5" />
        <span className="max-sm:sr-only">Templates</span>
      </button>
      <Sheet
        open={open}
        onClose={() => setOpen(false)}
        title={`Ready-made ${surface.title.toLowerCase()}`}
        subtitle="Add the ones you need. You can change them afterwards."
      >
        <EntityStarterGrid
          surface={surface}
          existingRows={existing.data?.items ?? []}
          onInstalled={() => existing.reload()}
        />
      </Sheet>
    </>
  );
}
