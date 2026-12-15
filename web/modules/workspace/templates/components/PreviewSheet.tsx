import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatList } from '@erp/kit/format';
import { erpRequest, getEntity } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Sheet } from '@erp/components/Sheet';
import { partialsUsed, type DocumentKind } from '../lib/catalog';
import { designerPath, loadStandardLayout, templateRecordPath } from '../lib/requests';

export interface PreviewTarget {
  readonly kind: DocumentKind;
  /** A template id, or null for the standard layout / inline starter markup. */
  readonly templateId: string | null;
  readonly inlineContent?: string | undefined;
  readonly title: string;
}

const LINK = cn(chromeText.sm, focusRing, 'font-medium text-[var(--eh-ink)] underline');

async function templateMarkup(id: string, signal: AbortSignal): Promise<string> {
  const record = await getEntity('Template', id, signal);
  return typeof record['content'] === 'string' ? record['content'] : '';
}

async function renderPreview(
  target: PreviewTarget,
  signal: AbortSignal,
): Promise<{ html: string; content: string }> {
  const content =
    target.inlineContent ??
    (target.templateId
      ? await templateMarkup(target.templateId, signal)
      : await loadStandardLayout(signal));
  const rendered = unwrapData<{ html?: unknown } | null>(
    await erpRequest('/api/v1/templates/preview', {
      method: 'POST',
      read: true,
      body: { category: target.kind, content },
      signal,
    }),
  );
  return { html: typeof rendered?.html === 'string' ? rendered.html : '', content };
}

/** A template (or the standard layout) rendered against sample data (`POST /templates/preview`). */
export function PreviewSheet({
  target,
  onClose,
}: {
  readonly target: PreviewTarget | null;
  readonly onClose: () => void;
}) {
  const key = target
    ? `templates:preview:${target.kind}:${target.templateId ?? (target.inlineContent ? target.title : 'standard')}`
    : null;
  const preview = useErpResource(key, (signal) =>
    target ? renderPreview(target, signal) : Promise.resolve({ html: '', content: '' }),
  );
  const partials = preview.data ? partialsUsed(preview.data.content) : [];
  return (
    <Sheet
      open={target !== null}
      onClose={onClose}
      title={target?.title ?? 'Preview'}
      subtitle="Rendered with sample data"
      footer={
        <span className="flex flex-wrap items-center gap-3">
          {target?.templateId ? (
            <Link to={templateRecordPath(target.templateId)} className={LINK}>
              Open the template
            </Link>
          ) : (
            <Link to={erpModulePath('templates', 'standard')} className={LINK}>
              View the standard markup
            </Link>
          )}
          {target && (
            <Link to={designerPath(target.kind, target.templateId)} className={LINK}>
              {target.templateId ? 'Edit in the designer' : 'Start a copy in the designer'}
            </Link>
          )}
        </span>
      }
    >
      <PanelBoundary what="this preview" resetKeys={[key]}>
        {preview.error && !preview.data ? (
          <LoadFailed
            title="Could not render this preview"
            error={preview.error}
            onRetry={preview.reload}
          />
        ) : !preview.data ? (
          <Skeleton className="h-[60vh]" ariaLabel="Rendering the preview" />
        ) : (
          <div className="flex flex-col gap-2">
            {partials.length > 0 && (
              <p
                className={cn(chromeText.xs, 'text-ink3')}
              >{`Uses partials: ${formatList(partials)}`}</p>
            )}
            <iframe
              title={`${target?.title ?? 'Document'} preview`}
              sandbox=""
              srcDoc={preview.data.html}
              className="h-[70vh] w-full rounded-[var(--radius)] border border-edge bg-white"
            />
          </div>
        )}
      </PanelBoundary>
    </Sheet>
  );
}
