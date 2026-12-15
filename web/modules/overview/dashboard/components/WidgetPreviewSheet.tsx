import { useRef, useState } from 'react';
import { SkeletonText } from '@linearbits/sdk/ui';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { queryRemoteWidgetData, type WidgetInstanceRecord } from '../lib/dashboardDesigner';
import { JsonBlock } from './JsonBlock';

interface PreviewState {
  readonly target: WidgetInstanceRecord;
  readonly loading: boolean;
  readonly data: unknown;
  readonly error: string | null;
}

/** Runs a saved widget's live query for the designer's preview sheet. */
export function useWidgetPreview(tenantId: string, companyId: string | undefined) {
  const [preview, setPreview] = useState<PreviewState | null>(null);
  const previewSeq = useRef(0);

  const open = async (inst: WidgetInstanceRecord) => {
    const seq = ++previewSeq.current;
    setPreview({ target: inst, loading: true, data: null, error: null });
    let next: Pick<PreviewState, 'data' | 'error'>;
    try {
      const data = await queryRemoteWidgetData({
        tenant_id: tenantId,
        ...(companyId ? { company_id: companyId } : {}),
        widget_type_key: inst.widget_type_key,
        config: inst.config ?? {},
        period: typeof inst.config?.['period'] === 'string' ? inst.config['period'] : '30d',
      });
      next = { data, error: null };
    } catch (err) {
      next = {
        data: null,
        error: err instanceof Error ? err.message : 'Could not query widget data',
      };
    }
    // A later preview (or closing the sheet) supersedes this answer.
    if (seq !== previewSeq.current) return;
    setPreview((current) => current && { ...current, ...next, loading: false });
  };

  const close = () => {
    previewSeq.current += 1;
    setPreview(null);
  };

  return { preview, open, close };
}

/** The live query answer for one saved widget, its failure with a retry, or a skeleton while it runs. */
export function WidgetPreviewSheet({
  preview,
  onRetry,
  onClose,
}: {
  readonly preview: PreviewState | null;
  readonly onRetry: (target: WidgetInstanceRecord) => void;
  readonly onClose: () => void;
}) {
  return (
    <Sheet
      open={preview !== null}
      onClose={onClose}
      title={preview?.target.title ?? 'Widget preview'}
      subtitle={preview ? `Type: ${preview.target.widget_type_key}` : undefined}
    >
      {preview?.loading ? (
        <div role="status" aria-label="Running live widget query">
          <SkeletonText lines={6} />
        </div>
      ) : preview?.error ? (
        <LoadFailed
          title="The widget query failed"
          error={preview.error}
          onRetry={() => onRetry(preview.target)}
        />
      ) : (
        <JsonBlock label="Query response" className="max-h-96">
          {JSON.stringify(preview?.data ?? null, null, 2)}
        </JsonBlock>
      )}
    </Sheet>
  );
}
