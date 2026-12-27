import { lazy, Suspense, useRef, useState } from 'react';
import { LayoutTemplateIcon, PencilIcon, PrinterIcon, ReceiptTextIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel } from '@erp/kit/entity';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, SplitView } from '@erp/components/PageKit';
import { LoadFailed } from '@erp/components/HubParts';
import { Segments } from '@erp/components/Segments';

const ReceiptStarterSheet = lazy(() =>
  import('../components/ReceiptStarterSheet').then((m) => ({ default: m.ReceiptStarterSheet })),
);

const PAPER: Readonly<Record<string, string>> = { '80': '80 mm', '58': '58 mm', A4: 'A4' };
const LANGUAGES: readonly ('en' | 'ar')[] = ['en', 'ar'];

/**
 * Receipt templates as they print (`previewReceiptTemplate`): a sample sale
 * rendered by the server with each template's header, footer, switches,
 * paper width, and language.
 */
export default function ReceiptPreviewPage() {
  const can = useErpCan();
  const [language, setLanguage] = useQueryParam<'en' | 'ar'>('lang', 'en', { allowed: LANGUAGES });
  const [templateId, setTemplate] = useQueryParam('template', '');
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState(480);
  const [choosing, setChoosing] = useState(false);
  const canCreate = can('receipt_templates:create');
  const templates = useErpResource('entity:ReceiptTemplate:pos-preview', (signal) =>
    listEntities('ReceiptTemplate', {
      sort: 'name',
      size: 100,
      fields: ['id', 'name', 'paper_size', 'is_default', 'is_active'],
      signal,
    }),
  );
  const rows = templates.data?.items ?? [];
  const chosen =
    rows.find((t) => t.id === templateId) ?? rows.find((t) => t['is_default'] === true) ?? rows[0];
  const id = typeof chosen?.id === 'string' ? chosen.id : '';
  const preview = useErpResource(
    id ? `pos:template-preview:${id}:${language}` : null,
    async (signal) => {
      const res = await callErpFunction<Record<string, unknown> | null>(
        'previewReceiptTemplate',
        { template_id: id, language: language === 'ar' ? 'ar' : '' },
        signal,
      );
      const html = typeof res?.['html'] === 'string' ? res['html'] : '';
      if (!html) throw new Error('The server returned no preview.');
      return html;
    },
  );

  return (
    <ErpPage
      size="default"
      icon={ReceiptTextIcon}
      eyebrow="Point of sale"
      title="Receipt preview"
      description="How each receipt template prints, on a sample sale. Checkout prints the active default."
      actions={
        <>
          <Segments<'en' | 'ar'>
            label="Language"
            value={language}
            onChange={setLanguage}
            options={[
              { value: 'en', label: 'English' },
              { value: 'ar', label: 'Arabic' },
            ]}
          />
          {id && can('receipt_templates:update') && (
            <ButtonLink
              to={`${erpModulePath('pos', 'receipt-templates')}?record=${encodeURIComponent(id)}`}
              variant="ghost"
              icon={<PencilIcon className="size-3.5" />}
            >
              Edit template
            </ButtonLink>
          )}
          {canCreate && templates.data && (
            <Btn
              variant={rows.length === 0 ? 'primary' : 'ghost'}
              icon={<LayoutTemplateIcon className="size-3.5" />}
              onClick={() => setChoosing(true)}
            >
              Ready-made receipts
            </Btn>
          )}
        </>
      }
    >
      <SplitView
        inspectorTitle="Templates"
        prefKey="templates"
        width="18rem"
        inspector={
          templates.error ? (
            <LoadFailed
              bare
              title="Could not load receipt templates."
              error={templates.error}
              onRetry={templates.reload}
            />
          ) : templates.loading && rows.length === 0 ? (
            <div className="flex flex-col gap-1.5 p-1.5">
              {[0, 1, 2].map((i) => (
                <Skeleton
                  key={i}
                  className="h-8 w-full"
                  {...(i === 0 ? { ariaLabel: 'Loading receipt templates' } : {})}
                />
              ))}
            </div>
          ) : rows.length === 0 ? (
            <EmptyState
              className="py-6"
              icon={<ReceiptTextIcon />}
              title="No receipt template yet"
              hint="Checkout prints its built-in receipt until you add one."
              action={
                canCreate ? (
                  <ButtonLink
                    to={`${erpModulePath('pos', 'receipt-templates')}?new=1`}
                    size="xs"
                    variant="ghost"
                  >
                    Start with an empty one
                  </ButtonLink>
                ) : undefined
              }
            />
          ) : (
            <ul aria-label="Receipt templates" className="flex flex-col p-1.5">
              {rows.map((t) => (
                <li key={String(t.id)}>
                  <button
                    tabIndex={0}
                    type="button"
                    aria-pressed={t.id === id}
                    onClick={() => setTemplate(String(t.id))}
                    className={cn(
                      focusRing,
                      chromeText.sm,
                      'flex min-h-8 w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-start hover:bg-panel2',
                      t.id === id && 'bg-[var(--eh-soft)] text-[var(--eh-ink)]',
                    )}
                  >
                    <span className="min-w-0 flex-1 truncate">{pickRecordLabel(t)}</span>
                    <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>
                      {[
                        PAPER[String(t['paper_size'] ?? '')] ?? '',
                        t['is_default'] === true ? 'Default' : '',
                        t['is_active'] === false ? 'Off' : '',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )
        }
      >
        <ErpSection
          id="preview"
          title={chosen ? pickRecordLabel(chosen) : 'Preview'}
          description={
            chosen
              ? [
                  PAPER[String(chosen['paper_size'] ?? '')],
                  language === 'ar' ? 'Arabic' : 'English',
                ]
                  .filter(Boolean)
                  .join(' · ')
              : undefined
          }
          collapsible={false}
          landmark
          padded
          resetKeys={[id, language]}
          actions={
            preview.data && (
              <Btn
                size="xs"
                variant="ghost"
                icon={<PrinterIcon className="size-3" />}
                onClick={() => frame.current?.contentWindow?.print()}
              >
                Test print
              </Btn>
            )
          }
        >
          {!id ? (
            <EmptyState
              className="py-8"
              icon={<ReceiptTextIcon />}
              title={templates.loading ? 'Loading the templates' : 'Choose a template'}
              hint="Its sample receipt prints here as checkout would print it."
            />
          ) : preview.error ? (
            <LoadFailed
              bare
              title="Could not load the preview."
              error={preview.error}
              onRetry={preview.reload}
            />
          ) : !preview.data ? (
            <Skeleton className="h-96 w-full" ariaLabel="Loading the preview" />
          ) : (
            // The server's sample receipt; no scripts run inside it.
            <iframe
              ref={frame}
              title="Receipt preview"
              sandbox="allow-same-origin allow-modals"
              srcDoc={preview.data}
              onLoad={() => {
                const doc = frame.current?.contentDocument;
                if (doc) {
                  setHeight(Math.min(1600, Math.max(240, doc.documentElement.scrollHeight + 8)));
                }
              }}
              style={{ height }}
              className="mx-auto block w-full max-w-md rounded-[var(--radius)] border border-edge bg-panel"
            />
          )}
        </ErpSection>
      </SplitView>
      {choosing && (
        <Suspense fallback={null}>
          <ReceiptStarterSheet
            taken={rows.map((row) => String(row['name'] ?? ''))}
            hasDefault={rows.some((row) => row['is_default'] === true)}
            onClose={() => setChoosing(false)}
            onAdded={(added) => {
              setChoosing(false);
              if (added) setTemplate(added);
            }}
          />
        </Suspense>
      )}
    </ErpPage>
  );
}
