import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatList } from '@erp/kit/format';
import { useReviewResource } from '@erp/components/useReviewResource';
import { LoadFailed } from '@erp/components/HubParts';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Sheet } from '@erp/components/Sheet';
import { partialsUsed } from '../lib/catalog';
import { previewKey, renderPreview, type PreviewTarget } from '../lib/preview';
import { customizePath, designerPath, templateRecordPath } from '../lib/requests';

const LINK = cn(chromeText.sm, focusRing, 'font-medium text-[var(--eh-ink)] underline');

/** A template (or the standard layout) rendered against sample data (`POST /templates/preview`). */
export function PreviewSheet({
  target,
  onClose,
  allowCopy = true,
  showStandardLink = true,
}: {
  readonly target: PreviewTarget | null;
  readonly onClose: () => void;
  readonly allowCopy?: boolean;
  readonly showStandardLink?: boolean;
}) {
  const key = target ? previewKey(target) : null;
  const preview = useReviewResource(key, (signal) =>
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
          {target && (target.templateId || allowCopy) && (
            <Link
              to={
                target.starter
                  ? customizePath(target.kind, target.starter.id)
                  : designerPath(target.kind, target.templateId)
              }
              className={LINK}
            >
              {target.templateId ? 'Edit in the designer' : 'Customize a copy'}
            </Link>
          )}
          {target?.templateId && (
            <>
              {allowCopy && (
                <Link to={customizePath(target.kind, target.templateId)} className={LINK}>
                  Customize a copy
                </Link>
              )}
              <Link to={templateRecordPath(target.templateId)} className={LINK}>
                Open the template
              </Link>
            </>
          )}
          {showStandardLink && target && !target.templateId && !target.starter && (
            <Link to={erpModulePath('templates', 'standard')} className={LINK}>
              View the standard markup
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
