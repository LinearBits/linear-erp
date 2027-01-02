import { lazy, Suspense, useState } from 'react';
import { LayoutTemplateIcon, PencilIcon, ReceiptTextIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpGrid, SplitView } from '@erp/components/PageKit';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { PAPER, ReceiptPreviewFrame } from '../components/ReceiptPreviewFrame';
import { loadPages } from '../lib/loadPages';
import { Segments } from '@erp/components/Segments';

const ReceiptStarterSheet = lazy(() =>
  import('../components/ReceiptStarterSheet').then((m) => ({ default: m.ReceiptStarterSheet })),
);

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
  const [query, setQuery] = useQueryText('q');
  const [paper, setPaper] = useQueryParam('paper', '');
  const [compare, setCompare] = useQueryParam('compare', '');
  const [choosing, setChoosing] = useState(false);
  const canCreate = can('receipt_templates:create');
  const templates = useErpResource('entity:ReceiptTemplate:pos-preview', async (signal) => {
    const result = await loadPages(
      'ReceiptTemplate',
      {
        sort: 'name',
        fields: ['id', 'name', 'paper_size', 'is_default', 'is_active', 'updated_at'],
      },
      signal,
    );
    return { items: result.rows, total: result.total };
  });
  const rows = templates.data?.items ?? [];
  const term = query.trim().toLowerCase();
  const visible = rows.filter(
    (row) =>
      (!paper || String(row['paper_size'] ?? '').toUpperCase() === paper) &&
      (!term || pickRecordLabel(row).toLowerCase().includes(term)),
  );
  const chosen = templateId
    ? rows.find((t) => t.id === templateId)
    : (rows.find((t) => t['is_default'] === true && t['is_active'] !== false) ??
      rows.find((t) => t['is_active'] !== false) ??
      rows[0]);
  const id = typeof chosen?.id === 'string' ? chosen.id : '';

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
          {id && (
            <Btn
              variant="quiet"
              aria-pressed={compare === '1'}
              onClick={() => setCompare(compare === '1' ? null : '1')}
            >
              Compare languages
            </Btn>
          )}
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
            <div className="flex flex-col gap-2 p-1.5">
              <SearchField
                label="Search templates"
                placeholder="Template name"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                slashFocus
              />
              <select
                aria-label="Paper size"
                className={INPUT_CLS}
                value={paper}
                onChange={(event) => setPaper(event.target.value)}
              >
                <option value="">All paper sizes</option>
                {Object.entries(PAPER).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
              {visible.length === 0 && (
                <NoMatches
                  query={query}
                  onClear={() => {
                    setPaper(null);
                    setQuery('');
                  }}
                />
              )}
              <ul aria-label="Receipt templates" className="flex flex-col">
                {visible.map((t) => (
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
                          PAPER[String(t['paper_size'] ?? '').toUpperCase()] ?? '',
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
              {templates.data && templates.data.total > rows.length && (
                <p
                  className={cn(chromeText.xs, 'text-warn')}
                >{`Showing the first ${rows.length} of ${templates.data.total} templates.`}</p>
              )}
            </div>
          )
        }
      >
        {!id || !chosen ? (
          <EmptyState
            className="py-8"
            icon={<ReceiptTextIcon />}
            title={
              templates.loading
                ? 'Loading the templates'
                : templateId
                  ? 'Template unavailable'
                  : 'Choose a template'
            }
            hint="Its sample receipt prints here as checkout would print it."
            action={
              templateId &&
              !templates.loading && (
                <Btn variant="quiet" onClick={() => setTemplate(null)}>
                  Choose the default
                </Btn>
              )
            }
          />
        ) : (
          <ErpGrid min="18rem" align="start">
            <ReceiptPreviewFrame key={`${id}:${language}`} template={chosen} language={language} />
            {compare === '1' && (
              <ReceiptPreviewFrame
                key={`${id}:comparison:${language}`}
                template={chosen}
                language={language === 'en' ? 'ar' : 'en'}
                comparison
              />
            )}
          </ErpGrid>
        )}
      </SplitView>
      {choosing && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading receipt starters…
            </span>
          }
        >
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
