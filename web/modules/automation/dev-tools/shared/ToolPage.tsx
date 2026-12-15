import { useEffect, useState, type ReactNode } from 'react';
import { Skeleton } from '@linearbits/sdk/ui';
import { ensureReactFlowCssLoadedWithRetry } from '@/styles/ensureWorkspaceCss';
import { ErpPage } from '@erp/components/ErpPage';
import type { ToolFrameProps } from './frame';
import { subscribeDevToolsCloudHydration, syncDevToolsToCloud } from './storage';
import type { ToolMeta } from './tools';

/** One tool as an ERP screen: its controls in the page header, its body filling the rest. */
export function ToolPage({
  meta,
  actions,
  extra,
  children,
}: ToolFrameProps & { readonly meta: ToolMeta; readonly extra?: ReactNode }) {
  useEffect(() => {
    const stopHydration = subscribeDevToolsCloudHydration();
    const onHide = () => syncDevToolsToCloud();
    window.addEventListener('pagehide', onHide);
    return () => {
      stopHydration();
      window.removeEventListener('pagehide', onHide);
      syncDevToolsToCloud();
    };
  }, []);
  return (
    <ErpPage
      icon={meta.icon}
      title={meta.title}
      description={meta.description}
      actions={
        <>
          {actions}
          {extra}
        </>
      }
      fill
    >
      {children}
    </ErpPage>
  );
}

/**
 * React Flow's stylesheet, loaded through Learn's loader. A board measures its
 * nodes on mount, so it waits for the sheet; a failed load still opens the tool.
 */
export function useReactFlowCss(): boolean {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    let live = true;
    const done = () => {
      if (live) setReady(true);
    };
    ensureReactFlowCssLoadedWithRetry().then(done, done);
    return () => {
      live = false;
    };
  }, []);
  return ready;
}

/** The page frame while a board's stylesheet loads. */
export function ToolLoading({ meta }: { readonly meta: ToolMeta }) {
  return (
    <ToolPage meta={meta} actions={null}>
      <div
        className="flex flex-1 flex-wrap items-center justify-center gap-[var(--erp-section-gap,0.75rem)] p-[var(--hpad,1rem)]"
        aria-busy="true"
      >
        <Skeleton className="h-40 w-72" ariaLabel={`Loading ${meta.title}`} />
        <Skeleton className="h-40 w-72" />
      </div>
    </ToolPage>
  );
}
