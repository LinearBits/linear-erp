import { useMemo, useState } from 'react';
import { CheckIcon, LayoutTemplateIcon, PlusIcon, SparklesIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, RADIUS_CTRL, useToast } from '@linearbits/sdk/ui';
import {
  nounInSentence,
  titleFieldOf,
  type ErpEntitySurface,
  type ErpRecord,
  type ErpStarterTemplate,
} from '@erp/kit/entity';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { createEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from './ErpFormError';
import { Sheet } from './Sheet';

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
    ...item.payload,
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
  const templates = surface.starterTemplates ?? [];
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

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

  const missing = templates.filter((t) => !addedIds.has(t.id));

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
      if (createdCount > 0) invalidateSurface(surface);
      setError(
        err instanceof Error && err.message
          ? err.message
          : `Could not add all starter ${surface.title.toLowerCase()}.`,
      );
    } finally {
      setBusyId(null);
    }
  };

  if (templates.length === 0) return null;

  return (
    <div className="flex flex-col gap-3">
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <SparklesIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>
            Predefined {surface.title.toLowerCase()} ({templates.length - missing.length} of{' '}
            {templates.length} added)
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
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {templates.map((tpl) => {
          const added = addedIds.has(tpl.id);
          return (
            <div
              key={tpl.id}
              className="flex items-start justify-between gap-2.5 rounded-[var(--radius)] border border-edge bg-panel p-2.5"
            >
              <div className="min-w-0">
                <div className={cn(chromeText.sm, 'font-medium text-ink')}>{tpl.label}</div>
                {tpl.description && (
                  <p className={cn(chromeText.xs, 'mt-0.5 mb-0 text-ink3')}>{tpl.description}</p>
                )}
              </div>
              {added ? (
                <Chip tone="good">
                  <CheckIcon aria-hidden="true" className="me-1 inline size-3" />
                  Added
                </Chip>
              ) : (
                <Btn
                  size="sm"
                  variant="quiet"
                  icon={<PlusIcon className="size-3.5" />}
                  loading={busyId === tpl.id}
                  disabled={busyId !== null}
                  onClick={() => void installOne(tpl)}
                >
                  Add
                </Btn>
              )}
            </div>
          );
        })}
      </div>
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
  if (!surface.starterTemplates?.length) return null;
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

  if (!mayCreate || !surface.starterTemplates?.length) return null;

  return (
    <>
      <button
        tabIndex={0}
        type="button"
        title={`Add predefined ${surface.title.toLowerCase()}`}
        aria-label={`Templates for ${surface.title.toLowerCase()}`}
        onClick={() => setOpen(true)}
        className={cn(
          RADIUS_CTRL,
          focusRing,
          'erp-tool inline-flex h-7 items-center gap-1 border border-transparent bg-panel/80 px-2 text-[0.72rem] font-medium text-ink2 hover:border-edge hover:text-ink pointer-coarse:h-11',
        )}
      >
        <LayoutTemplateIcon aria-hidden="true" className="size-3.5" />
        <span className="max-sm:sr-only">Templates</span>
      </button>
      <Sheet
        open={open}
        onClose={() => setOpen(false)}
        title={`Starter ${surface.title.toLowerCase()}`}
        subtitle="Add predefined records to your workspace in one click"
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
