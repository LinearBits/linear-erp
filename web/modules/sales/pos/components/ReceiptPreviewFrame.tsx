import { useRef, useState } from 'react';
import { PrinterIcon } from 'lucide-react';
import { Btn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';

export const PAPER: Readonly<Record<string, string>> = { '80': '80 mm', '58': '58 mm', A4: 'A4' };

export function ReceiptPreviewFrame({
  template,
  language,
  comparison = false,
}: {
  readonly template: ErpRecord;
  readonly language: 'en' | 'ar';
  readonly comparison?: boolean;
}) {
  const id = String(template.id);
  const paper = String(template['paper_size'] ?? '').toUpperCase();
  const title = language === 'ar' ? 'Arabic' : 'English';
  const toast = useToast();
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState(480);
  const [loaded, setLoaded] = useState<string | null>(null);
  const preview = useErpResource(
    `pos:template-preview:${id}:${language}:${String(template['updated_at'] ?? '')}`,
    async (signal) => {
      const res = await callErpFunction<Record<string, unknown> | null>(
        'previewReceiptTemplate',
        { template_id: id, language: language === 'ar' ? 'ar' : '' },
        signal,
      );
      const html = typeof res?.['html'] === 'string' ? res['html'] : '';
      if (!html.trim()) throw new Error('The server returned no preview.');
      return html;
    },
  );
  const print = () => {
    try {
      if (!frame.current?.contentWindow) throw new Error();
      frame.current.contentWindow.print();
    } catch {
      toast.push('The browser could not print this preview. Try again.', 'error');
    }
  };
  return (
    <ErpSection
      id={comparison ? 'comparison' : 'preview'}
      title={pickRecordLabel(template)}
      description={[PAPER[paper], title].filter(Boolean).join(' · ')}
      collapsible={false}
      landmark
      padded
      resetKeys={[id, language]}
      actions={
        <>
          <RefreshButton
            loading={preview.loading}
            updatedAt={preview.updatedAt}
            onClick={preview.reload}
          />
          {preview.data && (
            <Btn
              size="xs"
              variant="ghost"
              icon={<PrinterIcon className="size-3" />}
              disabled={preview.loading || loaded !== preview.data}
              onClick={print}
            >
              Test print
            </Btn>
          )}
        </>
      }
    >
      {preview.error ? (
        <LoadFailed
          bare
          title="Could not load the preview."
          error={preview.error}
          onRetry={preview.reload}
        />
      ) : !preview.data ? (
        <Skeleton className="h-96 w-full" ariaLabel="Loading the preview" />
      ) : (
        <iframe
          ref={frame}
          title={comparison ? `Receipt preview in ${title}` : 'Receipt preview'}
          sandbox="allow-same-origin allow-modals"
          srcDoc={preview.data}
          onLoad={() => {
            const doc = frame.current?.contentDocument;
            if (!doc?.body) return;
            setHeight(Math.min(1600, Math.max(240, doc.body.scrollHeight + 8)));
            setLoaded(preview.data ?? null);
          }}
          style={{ height, maxWidth: paper === 'A4' ? '210mm' : '28rem' }}
          className="mx-auto block w-full rounded-[var(--radius)] border border-edge bg-panel"
        />
      )}
    </ErpSection>
  );
}
