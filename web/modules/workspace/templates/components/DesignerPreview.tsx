import {
  AlertTriangleIcon,
  CheckCircle2Icon,
  Loader2Icon,
  MonitorIcon,
  SmartphoneIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import type { PreviewState } from '../hooks/useLivePreview';

export type PreviewWidth = 'page' | 'narrow';

export const PREVIEW_WIDTHS = [
  { value: 'page', label: 'Page' },
  { value: 'narrow', label: 'Narrow' },
] as const satisfies readonly { value: PreviewWidth; label: string }[];

/** The layout rendered with the server's sample document, at page or phone width. */
export function DesignerPreview({
  preview,
  live,
  width,
  onWidth,
  onRender,
}: {
  readonly preview: PreviewState;
  readonly live: boolean;
  readonly width: PreviewWidth;
  readonly onWidth: (width: PreviewWidth) => void;
  readonly onRender: () => void;
}) {
  const WidthIcon = width === 'page' ? MonitorIcon : SmartphoneIcon;
  return (
    <ErpSection
      title="Preview"
      actions={
        <>
          {preview.busy ? (
            <Loader2Icon
              role="img"
              aria-label="Rendering"
              className="size-3.5 animate-spin text-ink3 motion-reduce:animate-none"
            />
          ) : preview.error ? (
            <AlertTriangleIcon
              role="img"
              aria-label="Did not render"
              className="size-3.5 text-bad"
            />
          ) : preview.html ? (
            <CheckCircle2Icon role="img" aria-label="Rendered" className="size-3.5 text-good" />
          ) : null}
          <Segments
            label="Preview width"
            value={width}
            onChange={onWidth}
            options={PREVIEW_WIDTHS}
          />
        </>
      }
    >
      <div className="flex flex-col gap-2 p-2">
        {preview.error && <ErpFormError quiet>{preview.error}</ErpFormError>}
        <div className="flex justify-center overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-2">
          {preview.html ? (
            <iframe
              title="Rendered preview with sample data"
              sandbox=""
              srcDoc={preview.html}
              className={cn(
                'h-[60vh] bg-white shadow-sm',
                width === 'page' ? 'w-full max-w-[52rem]' : 'w-[22rem] max-w-full',
                preview.error && 'opacity-60',
              )}
            />
          ) : (
            <EmptyState
              className="h-[60vh] w-full justify-center"
              icon={<WidthIcon />}
              title={
                live
                  ? 'The preview appears as soon as the markup renders.'
                  : 'Press Render to see it.'
              }
              {...(live
                ? {}
                : {
                    action: (
                      <Btn variant="ghost" disabled={preview.busy} onClick={onRender}>
                        Render
                      </Btn>
                    ),
                  })}
            />
          )}
        </div>
        <p className={cn(chromeText.xs, 'text-ink3')}>
          Filled with the sample document: Sample Company, two lines, EGP 1,368.00.
        </p>
      </div>
    </ErpSection>
  );
}
