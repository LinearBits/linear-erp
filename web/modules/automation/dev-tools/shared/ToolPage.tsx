import { useEffect, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Skeleton } from '@linearbits/sdk/ui';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { ensureReactFlowCssLoadedWithRetry } from '@/shell/erpHostSeam';
import { ErpPage } from '@erp/components/ErpPage';
import type { ToolFrameProps } from './frame';
import { subscribeDevToolsCloudHydration, syncDevToolsToCloud } from './storage';
import type { ToolMeta } from './tools';

type ToolPageProps = ToolFrameProps & { readonly meta: ToolMeta; readonly extra?: ReactNode };

export function ToolPage(props: ToolPageProps) {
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
  return <ToolPageLayout {...props} />;
}

function ToolPageLayout({ meta, actions, extra, children }: ToolPageProps) {
  return (
    <ErpPage
      size="full"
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
  const { queryClient } = useAppRuntime();
  const { data } = useQuery(
    {
      queryKey: ['erp', 'devtools', 'react-flow-css'],
      queryFn: () =>
        ensureReactFlowCssLoadedWithRetry().then(
          () => true,
          () => true,
        ),
      staleTime: Infinity,
      gcTime: Infinity,
    },
    queryClient,
  );
  return data === true;
}

/** The page frame while a board's stylesheet loads. */
export function ToolLoading({ meta }: { readonly meta: ToolMeta }) {
  return (
    <ToolPageLayout meta={meta} actions={null}>
      <div
        className="flex flex-1 flex-wrap items-center justify-center gap-[var(--erp-section-gap,0.75rem)] p-[var(--hpad,1rem)]"
        aria-busy="true"
      >
        <Skeleton className="h-40 w-72" ariaLabel={`Loading ${meta.title}`} />
        <Skeleton className="h-40 w-72" />
      </div>
    </ToolPageLayout>
  );
}
