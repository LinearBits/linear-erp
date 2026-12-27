import { Suspense, useState } from 'react';
import { LayoutTemplateIcon } from 'lucide-react';
import { cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import { useErpCan } from '@erp/hooks/useErpSession';
import { hasStarters } from '@erp/hooks/useSurfaceTemplates';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { EntityStarterGrid } from './lazyTemplates';
import { Sheet } from './Sheet';

const GRID_LOADING = <div aria-hidden="true" className="h-40" />;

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
      <Suspense fallback={GRID_LOADING}>
        <EntityStarterGrid surface={surface} existingRows={existingRows} onInstalled={onReload} />
      </Suspense>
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
        <Suspense fallback={GRID_LOADING}>
          <EntityStarterGrid
            surface={surface}
            existingRows={existing.data?.items ?? []}
            onInstalled={() => existing.reload()}
          />
        </Suspense>
      </Sheet>
    </>
  );
}
