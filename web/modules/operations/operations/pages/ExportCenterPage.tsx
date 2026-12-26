import { useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { DownloadIcon, FileDownIcon, SlidersHorizontalIcon } from 'lucide-react';
import {
  Btn,
  cn,
  Field,
  INPUT_CLS,
  Notice,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { exportErpEntities } from '@erp-platform/api/platformApi';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { downloadText } from '../lib/download';
import {
  EXPORT_LABELS,
  EXPORTABLE_ENTITIES,
  exportRequest,
  isExportable,
  type ExportableEntity,
  type ExportFormat,
} from '../lib/exportRequest';

const FORMATS: readonly ExportFormat[] = ['csv', 'json'];

/** The last line the server adds to a CSV whose rows stopped coming (export routes.go). */
const CUT_SHORT = /\n# EXPORT INCOMPLETE[^\n]*\n?$/;

/**
 * `/erp/operations/export`: downloads one list as CSV or JSON. The picked
 * list and format live in the URL (`?entity=Customer&format=json`), so a link
 * opens the export ready to go.
 */
export default function ExportCenterPage() {
  const toast = useToast();
  const can = useErpCan();
  const formRef = useRef<HTMLElement>(null);
  const [entityName, setEntityName] = useQueryParam<ExportableEntity>('entity', 'Product', {
    allowed: EXPORTABLE_ENTITIES,
  });
  const [customEntity, setCustomEntity] = useState('');
  const [format, setFormat] = useQueryParam<ExportFormat>('format', 'csv', { allowed: FORMATS });
  const [columnsRaw, setColumnsRaw] = useState('');
  const [filtersRaw, setFiltersRaw] = useState('');
  const [filterError, setFilterError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const mayExport = can('reports:view') || can('export:create') || can('settings:view');

  const handleExport = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const built = exportRequest({
      entity: entityName,
      customEntity,
      format,
      columns: columnsRaw,
      filters: filtersRaw,
    });
    if ('filterError' in built) {
      flushSync(() => setFilterError(built.filterError));
      focusFirstInvalid(formRef.current);
      return;
    }
    const { request } = built;
    setBusy(true);
    try {
      const res = await exportErpEntities(request);
      if (CUT_SHORT.test(res.content)) {
        toast.push(
          'The export stopped before the last row, so nothing was saved. Try again, or narrow it with a filter.',
          'error',
        );
        return;
      }
      downloadText(res.filename, res.content, res.mimeType);
      const what = isExportable(request.entity_name)
        ? EXPORT_LABELS[request.entity_name]
        : request.entity_name;
      toast.push(`Exported ${what} as ${format.toUpperCase()}`, 'success');
    } catch (err) {
      toast.push(err instanceof Error && err.message ? err.message : 'Export failed', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpPage
      size="default"
      icon={FileDownIcon}
      eyebrow="Operations"
      title="Export data"
      description="Download any list as CSV or JSON, with only the columns and rows you need."
    >
      <ErpStack>
        {!mayExport && (
          <Notice
            badge="Access"
            badgeTone="warning"
            title="Permission note"
            description="Your workspace role restricts some entities; server permissions still enforce per-entity export access."
          />
        )}
        <ErpSection
          id="configure-export"
          title="Configure export"
          icon={SlidersHorizontalIcon}
          description="Pick what to export and the format. Leave columns and filter blank for every column and row."
          landmark
          padded
        >
          <ErpStack
            as="form"
            tight
            ref={formRef}
            onSubmit={(e) => void handleExport(e)}
            aria-busy={busy || undefined}
            className="max-w-2xl"
          >
            <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2">
              <Field label="Entity" dense>
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={entityName}
                  onChange={(e) => {
                    if (isExportable(e.target.value)) setEntityName(e.target.value);
                  }}
                >
                  {EXPORTABLE_ENTITIES.map((ent) => (
                    <option key={ent} value={ent}>
                      {EXPORT_LABELS[ent]}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Format" dense>
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={format}
                  onChange={(e) => setFormat(e.target.value === 'json' ? 'json' : 'csv')}
                >
                  <option value="csv">CSV spreadsheet</option>
                  <option value="json">JSON records</option>
                </select>
              </Field>
            </div>
            <Field label="Or custom entity name (optional)" dense>
              <TextInput
                value={customEntity}
                onChange={(e) => setCustomEntity(e.target.value)}
                placeholder="e.g. LoyaltyAccount"
                autoComplete="off"
                spellCheck={false}
              />
            </Field>
            <Field label="Columns (CSV comma-separated, blank for default)" dense>
              <TextInput
                value={columnsRaw}
                onChange={(e) => setColumnsRaw(e.target.value)}
                placeholder="id, name, sku, price, updated_at"
                autoComplete="off"
                spellCheck={false}
              />
            </Field>
            <Field label="Filter JSON (optional)" dense error={filterError}>
              <TextArea
                rows={3}
                value={filtersRaw}
                spellCheck={false}
                onChange={(e) => {
                  setFiltersRaw(e.target.value);
                  setFilterError(null);
                }}
                placeholder='{"status": "active"}'
                className={cn('font-mono text-xs', filterError && 'border-bad')}
              />
            </Field>
            <ErpToolbar
              label="Export"
              start={
                <Btn
                  type="submit"
                  variant="primary"
                  loading={busy}
                  icon={<DownloadIcon className="size-3.5" />}
                >
                  {busy ? 'Preparing download…' : 'Download export'}
                </Btn>
              }
            />
          </ErpStack>
        </ErpSection>
      </ErpStack>
    </ErpPage>
  );
}
