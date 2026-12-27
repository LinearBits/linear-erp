import { useMemo, useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { DownloadIcon, FileDownIcon, SlidersHorizontalIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Notice,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { exportErpEntities } from '@erp-platform/api/platformApi';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, humanize } from '@erp/kit/entity';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useCustomFields } from '@erp/hooks/useRoleView';
import { AdvancedOptions } from '@erp/components/AdvancedOptions';
import { ChoiceChecklist } from '@erp/components/ChoiceChecklist';
import { ErpPage } from '@erp/components/ErpPage';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useEntityFields } from '@erp/components/registryContext';
import { ExportFilterBuilder } from '../components/ExportFilterBuilder';
import { downloadText } from '../lib/download';
import {
  EXPORT_LABELS,
  EXPORTABLE_ENTITIES,
  exportRequest,
  isExportable,
  type ExportFilterRule,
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
  const [picked, setPicked] = useState<readonly string[]>([]);
  const [filterRules, setFilterRules] = useState<readonly ExportFilterRule[]>([]);
  const [filtersRaw, setFiltersRaw] = useState('');
  const [useRawFilters, setUseRawFilters] = useState(false);
  const [filterError, setFilterError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const recordType = customEntity.trim() || entityName;
  const listed = useEntityFields(recordType);
  const own = useCustomFields(recordType);
  const allFields = useMemo(() => {
    const seen = new Set<string>();
    return [...listed, ...own].filter((field) => {
      if (seen.has(field.key)) return false;
      seen.add(field.key);
      return true;
    });
  }, [listed, own]);
  const columnChoices = allFields.map((field) => ({
    value: field.key,
    label: field.label,
  }));

  const mayExport = can('reports:view') || can('export:create') || can('settings:view');

  const handleExport = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const built = exportRequest({
      entity: entityName,
      customEntity,
      format,
      columns: picked,
      filters: filtersRaw,
      filterRules,
      fields: allFields,
      useRawFilters,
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
        : humanize(pluralNoun(entityNoun(request.entity_name)));
      toast.push(`Exported ${what} as ${format.toUpperCase()}`, 'success');
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not export. Try again.',
        'error',
      );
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
            title="Some lists may be refused"
            description="You can export only the lists your role can see. Ask an administrator if you need another one."
          />
        )}
        <ErpSection
          id="configure-export"
          title="Choose what to download"
          icon={SlidersHorizontalIcon}
          description="The file has every row your role can see."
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
              <Field label="What to export" dense>
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={entityName}
                  onChange={(e) => {
                    if (isExportable(e.target.value)) {
                      setEntityName(e.target.value);
                      setPicked([]);
                      setFilterRules([]);
                      setFilterError(null);
                    }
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
                  <option value="csv">Spreadsheet (CSV)</option>
                  <option value="json">JSON, for other software</option>
                </select>
              </Field>
            </div>
            {format === 'csv' && columnChoices.length > 0 ? (
              <ChoiceChecklist
                legend="Columns"
                hint="Tick the ones you want, in order. Leave them all clear for every column."
                choices={columnChoices}
                value={picked}
                onChange={setPicked}
              />
            ) : (
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>The file has every column.</p>
            )}
            <AdvancedOptions reveal={filterError}>
              <ErpStack tight>
                <Field
                  label="Another record type"
                  hint="Its name in the API, such as LoyaltyAccount. It is exported instead of the list above."
                  dense
                >
                  <TextInput
                    value={customEntity}
                    onChange={(e) => {
                      setCustomEntity(e.target.value);
                      setPicked([]);
                      setFilterRules([]);
                      setFilterError(null);
                    }}
                    placeholder="LoyaltyAccount"
                    autoComplete="off"
                    spellCheck={false}
                  />
                </Field>
                <ExportFilterBuilder
                  fields={allFields}
                  rules={filterRules}
                  rawJson={filtersRaw}
                  useRawJson={useRawFilters}
                  error={filterError}
                  onRulesChange={(next) => {
                    setFilterRules(next);
                    setFilterError(null);
                  }}
                  onRawJsonChange={(next) => {
                    setFiltersRaw(next);
                    setFilterError(null);
                  }}
                  onToggleRawJson={(raw) => {
                    setUseRawFilters(raw);
                    setFilterError(null);
                  }}
                />
              </ErpStack>
            </AdvancedOptions>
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
