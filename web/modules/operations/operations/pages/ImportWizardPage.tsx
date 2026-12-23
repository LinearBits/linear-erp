import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft, FileUp, ListChecks } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { createEntity, erpRequest, updateEntity } from '@erp-platform/api/client';
import { gatherCustomFields } from '@erp-platform/api/customFields';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useCustomFields } from '@erp/hooks/useRoleView';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { rescueFocus } from '@erp/components/focusRescue';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { csvTable, type CsvTable } from '../lib/csvParse';
import { downloadImportTemplate } from '../lib/download';
import { IMPORT_TARGETS, type ImportTarget } from '../lib/importCatalog';
import { targetFor } from '../lib/importTarget';
import { withOwnFields } from '../lib/importTarget';
import { autoMap, buildImport, unmappedRequired, type ColumnMapping } from '../lib/importPlan';
import { runImport, type ImportProgress, type ImportResult } from '../lib/importRun';
import {
  applyRememberedMapping,
  encodeMapping,
  forgetRememberedMapping,
  loadRememberedMapping,
  saveRememberedMapping,
} from '../lib/mappingMemory';
import { ColumnMapper } from '../ui/ColumnMapper';
import { FileDropZone } from '../ui/FileDropZone';
import { ImportCheck } from '../ui/ImportCheck';
import { ImportOutcome } from '../ui/ImportOutcome';
import { ImportStepper, type ImportStep } from '../ui/ImportStepper';
import { ImportTargetPicker } from '../ui/ImportTargetPicker';

const MAX_BYTES = 5 * 1024 * 1024;
const MAX_ROWS = 5000;
const BATCH = 100;

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/** A 4xx the server sends about the data (one bad row), not an outage or a lost session. */
function isRowRefusal(err: unknown): boolean {
  return err instanceof ErpApiError && [400, 409, 412, 422].includes(err.status);
}

async function bulkCreate(entity: string, items: readonly Record<string, unknown>[]) {
  const body = unwrapData<{ results?: unknown } | null>(
    await erpRequest(`/api/v1/entities/${encodeURIComponent(entity)}/bulk-create`, {
      method: 'POST',
      body: { items: items.map(gatherCustomFields) },
    }),
  );
  return Array.isArray(body?.results) ? (body.results as { id?: unknown }[]) : [];
}

/**
 * `/erp/operations/import`: the CSV import wizard (linear-erp `ImportHub` and
 * `ImportWizard`): pick what to import, upload a file, match its columns to
 * the record's fields, check the rows, then import them in batches through
 * `bulk-create`, with every run kept in the import history. Leaving a loaded
 * file (another target, another file, closing the tab, or mid-import) asks
 * first.
 */
export default function ImportWizardPage() {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const [targetId, setTargetId] = useQueryParam('target', '');
  const targets = useMemo(
    () =>
      IMPORT_TARGETS.filter(
        (t) =>
          can(`${t.resource}:create`) &&
          (!enabled || enabled.size === 0 || t.backendModules.some((code) => enabled.has(code))),
      ).map((t) => targetFor(t, can)),
    [can, enabled],
  );
  const picked = targets.find((t) => t.id === targetId) ?? null;
  const own = useCustomFields(picked?.entity ?? '');
  const target = useMemo(() => picked && withOwnFields(picked, own), [picked, own]);

  const [step, setStep] = useState<ImportStep>('file');
  const [fileName, setFileName] = useState('');
  const [table, setTable] = useState<CsvTable | null>(null);
  const [fileError, setFileError] = useState<string | null>(null);
  const [mapping, setMapping] = useState<ColumnMapping>({});
  /** Fields whose column came from the last import's choices. */
  const [recalled, setRecalled] = useState<readonly string[]>([]);
  const session = useErpSession();
  const memoryScope = session.status === 'ready' ? session.selection.tenantId : '';
  const [progress, setProgress] = useState<ImportProgress | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);
  const [runError, setRunError] = useState<string | null>(null);
  const { guard, prompt } = useUnsavedChanges(
    target !== null && (step === 'map' || step === 'preview' || step === 'run'),
    {
      title: 'Drop this file?',
      body: 'Its rows have not been imported, so you would need to upload it again.',
    },
  );

  const stepRef = useRef<HTMLLIElement>(null);
  const stepKey = target ? step : 'target';
  const shownStep = useRef(stepKey);
  useEffect(() => {
    if (shownStep.current === stepKey) return;
    shownStep.current = stepKey;
    rescueFocus(stepRef);
  }, [stepKey]);

  const readId = useRef(0);
  useEffect(
    () => () => {
      readId.current++;
    },
    [targetId, memoryScope],
  );

  const reset = () => {
    readId.current++;
    setStep('file');
    setFileName('');
    setTable(null);
    setFileError(null);
    setMapping({});
    setRecalled([]);
    setProgress(null);
    setResult(null);
    setRunError(null);
  };

  const choose = (next: ImportTarget | null) => {
    reset();
    setTargetId(next?.id ?? null, { push: true });
  };

  const readFile = async (file: File | undefined) => {
    if (!file || !target) return;
    const id = ++readId.current;
    setFileError(null);
    if (file.size > MAX_BYTES) {
      setFileError('The file is larger than 5 MB. Split it into smaller files.');
      return;
    }
    try {
      const contents = await file.text();
      if (id !== readId.current) return;
      const parsed = csvTable(contents);
      if (parsed.headers.length === 0 || parsed.rows.length === 0) {
        setFileError('The file has no rows under its header line.');
        return;
      }
      if (parsed.rows.length > MAX_ROWS) {
        setFileError(
          `The file has ${countOf(parsed.rows.length, 'row')}; import at most ${formatCount(MAX_ROWS)} at a time.`,
        );
        return;
      }
      setFileName(file.name);
      setTable(parsed);
      const recall = applyRememberedMapping(
        loadRememberedMapping(memoryScope, target.id),
        parsed.headers,
        target.fields,
        autoMap(parsed.headers, target.fields),
      );
      setMapping(recall.mapping);
      setRecalled(recall.recalled);
      setStep('map');
    } catch (err) {
      if (id === readId.current) setFileError(errorText(err, 'Could not read the file.'));
    }
  };

  const plan = useMemo(
    () => (target && table ? buildImport(table.rows, target.fields, mapping, table.lines) : null),
    [target, table, mapping],
  );
  const missing = target ? unmappedRequired(target.fields, mapping) : [];

  const start = async () => {
    if (!target || !plan || !table) return;
    setStep('run');
    setRunError(null);
    setProgress({
      processed: 0,
      total: plan.records.length,
      created: 0,
      failed: plan.issues.length,
    });
    try {
      const outcome = await runImport(
        {
          entity: target.entity,
          entityLabel: target.label,
          fileName,
          totalRows: table.rows.length,
          records: plan.records,
          lines: plan.lines,
          issues: plan.issues,
          batchSize: BATCH,
        },
        {
          createHistory: (data) => createEntity('ImportHistory', data),
          updateHistory: (id, data) => updateEntity('ImportHistory', id, data),
          bulkCreate: (items) => bulkCreate(target.entity, items),
          createOne: (item) => createEntity(target.entity, item),
          isRowRefusal,
        },
        setProgress,
      );
      setResult(outcome);
    } catch (err) {
      setRunError(errorText(err, 'The import could not start.'));
    } finally {
      invalidateErpResources(`entity:${target.entity}:`);
      invalidateErpResources('entity:ImportHistory:');
      setStep('done');
    }
  };

  const headerActions = (
    <>
      <ButtonLink
        to={erpModulePath('operations', 'import-monitor')}
        variant="quiet"
        icon={<ListChecks className="size-3.5" />}
      >
        Import monitor
      </ButtonLink>
      {target && step !== 'run' && (
        <Btn
          variant="ghost"
          icon={<ArrowLeft className="size-3.5 rtl:-scale-x-100" />}
          onClick={() => guard(() => choose(null))}
        >
          All imports
        </Btn>
      )}
    </>
  );

  if (!target) {
    return (
      <ErpPage
        icon={FileUp}
        eyebrow="Operations"
        title="Import data"
        description="Bring records in from a spreadsheet saved as CSV. Each import is kept in the import history."
        actions={headerActions}
      >
        <ErpStack>
          <ImportStepper current="target" currentRef={stepRef} />
          {targets.length === 0 ? (
            <EmptyState
              icon={<FileUp />}
              title="Nothing you can import here"
              hint="Importing needs permission to create the records, and their module turned on."
            />
          ) : (
            <ImportTargetPicker targets={targets} onChoose={choose} />
          )}
        </ErpStack>
        {prompt}
      </ErpPage>
    );
  }

  return (
    <ErpPage
      icon={FileUp}
      eyebrow="Import data"
      title={`Import ${target.label.toLowerCase()}`}
      description={target.description}
      actions={headerActions}
    >
      <ErpStack>
        <ImportStepper current={step} currentRef={stepRef} />

        {step === 'file' && (
          <ErpSection id="upload" title="Upload a CSV file" collapsible={false} landmark padded>
            <FileDropZone
              hint={`The first line names the columns. Up to ${countOf(MAX_ROWS, 'row')} and 5 MB.`}
              error={fileError}
              onFile={(file) => void readFile(file)}
              onTemplate={() => downloadImportTemplate(target)}
            />
          </ErpSection>
        )}

        {step === 'map' && table && (
          <ColumnMapper
            target={target}
            table={table}
            fileName={fileName}
            mapping={mapping}
            recalled={recalled}
            missing={missing}
            onMappingChange={setMapping}
            onForget={() => {
              forgetRememberedMapping(memoryScope, target.id);
              setMapping(autoMap(table.headers, target.fields));
              setRecalled([]);
            }}
            onAnotherFile={() => guard(reset)}
            onNext={() => {
              saveRememberedMapping(memoryScope, target.id, encodeMapping(table.headers, mapping));
              setStep('preview');
            }}
          />
        )}

        {step === 'preview' && plan && (
          <ImportCheck
            target={target}
            fileName={fileName}
            rowsInFile={table?.rows.length ?? 0}
            mapping={mapping}
            plan={plan}
            onBack={() => setStep('map')}
            onStart={() => void start()}
          />
        )}

        {(step === 'run' || step === 'done') && (
          <ImportOutcome
            target={target}
            running={step === 'run'}
            progress={progress}
            result={result}
            runError={runError}
            onRestart={reset}
          />
        )}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
