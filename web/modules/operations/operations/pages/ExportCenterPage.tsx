import { useMemo, useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import {
  ArrowDownIcon,
  ArrowUpIcon,
  DownloadIcon,
  FileDownIcon,
  SlidersHorizontalIcon,
} from 'lucide-react';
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
import { matchTerms } from '@erp/kit/termSearch';
import { SearchField } from '@erp/components/HubParts';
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
  compileExportFilterRules,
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
  const [entityName, setEntityName] = useQueryParam<ExportableEntity>('entity', 'Product', {
    allowed: EXPORTABLE_ENTITIES,
  });
  return <ExportForm key={entityName} entityName={entityName} setEntityName={setEntityName} />;
}

function ExportForm({
  entityName,
  setEntityName,
}: {
  readonly entityName: ExportableEntity;
  readonly setEntityName: (entity: ExportableEntity) => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const formRef = useRef<HTMLElement>(null);
  const inFlight = useRef(false);
  const [customEntity, setCustomEntity] = useState('');
  const [format, setFormat] = useQueryParam<ExportFormat>('format', 'csv', { allowed: FORMATS });
  const [picked, setPicked] = useState<readonly string[]>([]);
  const [columnQuery, setColumnQuery] = useState('');
  const [filterRules, setFilterRules] = useState<readonly ExportFilterRule[]>([]);
  const [filtersRaw, setFiltersRaw] = useState('');
  const [initialJson, setInitialJson] = useState('');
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
  const matches = matchTerms(columnQuery);
  const columnChoices = allFields
    .filter((field) => matches(field.key, field.label))
    .map((field) => ({
      value: field.key,
      label: field.label,
    }));

  const mayExport = can('reports:view') || can('export:create') || can('settings:view');

  const moveColumn = (index: number, step: number) => {
    const next = [...picked];
    const [column] = next.splice(index, 1);
    if (!column) return;
    next.splice(index + step, 0, column);
    setPicked(next);
  };

  const toggleRaw = (raw: boolean) => {
    if (raw) {
      const result = compileExportFilterRules(filterRules, allFields);
      if ('filterError' in result) {
        setFilterError(result.filterError);
        return;
      }
      const json = result.filters ? JSON.stringify(result.filters, null, 2) : '';
      setFiltersRaw(json);
      setInitialJson(json);
    } else if (filtersRaw !== initialJson) {
      setFilterRules([]);
    }
    setUseRawFilters(raw);
    setFilterError(null);
  };

  const handleExport = async (e: FormEvent) => {
    e.preventDefault();
    if (inFlight.current) return;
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
    inFlight.current = true;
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
      inFlight.current = false;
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
          description="Filters apply to rows your role can access."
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
                  <option value="csv">Spreadsheet (CSV)</option>
                  <option value="json">JSON, for other software</option>
                </select>
              </Field>
            </div>
            {format === 'csv' && allFields.length > 0 ? (
              <>
                <SearchField
                  label="Find columns"
                  placeholder="Column name or field key"
                  value={columnQuery}
                  onChange={setColumnQuery}
                />
                <ChoiceChecklist
                  legend="Columns"
                  hint={
                    columnChoices.length
                      ? 'Leave all columns clear to export every column.'
                      : 'No matching columns.'
                  }
                  choices={columnChoices}
                  value={picked}
                  onChange={setPicked}
                />
                {picked.length > 0 && (
                  <div className="flex flex-col gap-1">
                    <div className="flex items-center justify-between">
                      <span className={cn(chromeText.sm, 'font-medium')}>
                        Export order ({picked.length})
                      </span>
                      <Btn variant="quiet" size="sm" onClick={() => setPicked([])}>
                        Clear columns
                      </Btn>
                    </div>
                    <ol className="m-0 list-decimal ps-5">
                      {picked.map((key, index) => {
                        const label = allFields.find((f) => f.key === key)?.label ?? key;
                        return (
                          <li key={key} className={chromeText.sm}>
                            <div className="flex items-center gap-1">
                              <span className="flex-1 truncate">{label}</span>
                              <Btn
                                variant="ghost"
                                size="sm"
                                aria-label={`Move ${label} up`}
                                disabled={!index}
                                icon={<ArrowUpIcon className="size-3.5" />}
                                onClick={() => moveColumn(index, -1)}
                              />
                              <Btn
                                variant="ghost"
                                size="sm"
                                aria-label={`Move ${label} down`}
                                disabled={index === picked.length - 1}
                                icon={<ArrowDownIcon className="size-3.5" />}
                                onClick={() => moveColumn(index, 1)}
                              />
                            </div>
                          </li>
                        );
                      })}
                    </ol>
                  </div>
                )}
              </>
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
                      setColumnQuery('');
                      setFilterRules([]);
                      setUseRawFilters(false);
                      setFiltersRaw('');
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
                  resetOnSwitch={useRawFilters && filtersRaw !== initialJson}
                  error={filterError}
                  onRulesChange={(next) => {
                    setFilterRules(next);
                    setFilterError(null);
                  }}
                  onRawJsonChange={(next) => {
                    setFiltersRaw(next);
                    setFilterError(null);
                  }}
                  onToggleRawJson={toggleRaw}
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
