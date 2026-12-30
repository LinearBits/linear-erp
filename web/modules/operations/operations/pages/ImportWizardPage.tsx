import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeftIcon, FileUpIcon, ListChecksIcon } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { readCsvFile } from '@erp/kit/csvBytes';
import { countOf, formatCount } from '@erp/kit/format';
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
import { targetFor, withOwnFields } from '../lib/importTarget';
import { autoMap, buildImport, unmappedRequired, type ColumnMapping } from '../lib/importPlan';
import { checkFile, moveImport, settleMatch, type MatchChoice as Choice } from '../lib/importRun';
import {
  applyRememberedMapping,
  encodeMapping,
  forgetRememberedMapping,
  loadRememberedMapping,
  saveRememberedMapping,
} from '../lib/mappingMemory';
import { ColumnMapper } from '../components/ColumnMapper';
import { FileDropZone } from '../components/FileDropZone';
import { ImportCheck, type FileCheck } from '../components/ImportCheck';
import { ImportOutcome } from '../components/ImportOutcome';
import { ImportStepper, type ImportStep } from '../components/ImportStepper';
import { ImportTargetPicker } from '../components/ImportTargetPicker';
import { MatchChoice } from '../components/MatchChoice';

const MAX_BYTES = 5 * 1024 * 1024;
const MAX_ROWS = 5000;
const SKIP: Choice = { onMatch: 'skip', field: '' };

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * `/erp/operations/import`: the CSV import wizard (linear-erp `ImportHub` and
 * `ImportWizard`): pick what to import, upload a file, match its columns to
 * the record's fields, have the server check the rows against what is already
 * there, then start it. The server does the import, so the page can be closed;
 * `?run=` opens it again. Leaving a loaded file (another target, another file,
 * closing the tab) asks first.
 */
export default function ImportWizardPage() {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const [targetId, setTargetId] = useQueryParam('target', '');
  const [runId, setRunId] = useQueryParam('run', '');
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

  const [fileStep, setFileStep] = useState<Exclude<ImportStep, 'done'>>('file');
  const session = useErpSession();
  const memoryScope = session.status === 'ready' ? session.selection.tenantId : '';
  const owner = JSON.stringify([
    memoryScope,
    session.status === 'ready' ? session.selection.companyId : '',
    targetId,
  ]);
  const [loadedFor, setLoadedFor] = useState('');
  const step: ImportStep = runId ? 'done' : loadedFor === owner ? fileStep : 'file';
  const [fileName, setFileName] = useState('');
  const [table, setTable] = useState<CsvTable | null>(null);
  const [fileError, setFileError] = useState<string | null>(null);
  const [mapping, setMapping] = useState<ColumnMapping>({});
  /** Fields whose column came from the last import's choices. */
  const [recalled, setRecalled] = useState<readonly string[]>([]);
  const [choice, setChoice] = useState<Choice>(SKIP);
  const [check, setCheck] = useState<FileCheck | null>(null);
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<string | null>(null);
  const { guard, prompt } = useUnsavedChanges(
    target !== null && (step === 'map' || step === 'preview'),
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
  const checking = useRef<AbortController | null>(null);
  useEffect(() => {
    setLoadedFor('');
    setTable(null);
    setCheck(null);
    setFileError(null);
  }, [owner]);
  useEffect(
    () => () => {
      readId.current++;
      checking.current?.abort();
    },
    [owner],
  );

  const reset = () => {
    readId.current++;
    checking.current?.abort();
    setFileStep('file');
    setLoadedFor('');
    setFileName('');
    setTable(null);
    setFileError(null);
    setMapping({});
    setRecalled([]);
    setChoice(SKIP);
    setCheck(null);
    setStartError(null);
    setRunId(null);
  };

  const choose = (next: ImportTarget | null) => {
    reset();
    setTargetId(next?.id ?? null, { push: true, resets: ['run'] });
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
      const contents = await readCsvFile(file);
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
      setLoadedFor(owner);
      setChoice(SKIP);
      setCheck(null);
      setStartError(null);
      setTable(parsed);
      const recall = applyRememberedMapping(
        loadRememberedMapping(memoryScope, target.id),
        parsed.headers,
        target.fields,
        autoMap(parsed.headers, target.fields),
      );
      setMapping(recall.mapping);
      setRecalled(recall.recalled);
      setFileStep('map');
    } catch (err) {
      if (id === readId.current) setFileError(errorText(err, 'Could not read the file.'));
    }
  };

  const plan = useMemo(
    () => (target && table ? buildImport(table.rows, target.fields, mapping, table.lines) : null),
    [target, table, mapping],
  );
  const missing = target ? unmappedRequired(target.fields, mapping) : [];

  const canUpdate = target !== null && can(`${target.resource}:edit`);
  const match = target
    ? settleMatch(choice.onMatch === 'update' && !canUpdate ? SKIP : choice, target, mapping)
    : SKIP;

  const checkRows = async () => {
    if (!target || !plan || missing.length || loadedFor !== owner) return;
    checking.current?.abort();
    const controller = new AbortController();
    checking.current = controller;
    setFileStep('preview');
    setStartError(null);
    try {
      const run = await checkFile(
        { target, fileName, plan, match },
        (progress) => {
          if (!controller.signal.aborted) setCheck({ state: 'working', progress });
        },
        controller.signal,
      );
      if (!controller.signal.aborted) setCheck({ state: 'ready', run });
    } catch (err) {
      if (!controller.signal.aborted) {
        setCheck({ state: 'failed', error: errorText(err, 'The rows could not be checked.') });
      }
    }
  };

  const start = async () => {
    if (
      check?.state !== 'ready' ||
      starting ||
      loadedFor !== owner ||
      check.run.entity !== target?.entity ||
      (check.run.on_match === 'update' && !canUpdate)
    )
      return;
    const id = readId.current;
    setStarting(true);
    setStartError(null);
    try {
      await moveImport('startImport', check.run.id);
      invalidateErpResources('entity:ImportHistory:');
      if (readId.current === id) {
        setLoadedFor('');
        setTable(null);
        setCheck(null);
        setRunId(check.run.id);
      }
    } catch (err) {
      if (readId.current === id) setStartError(errorText(err, 'The import could not start.'));
    } finally {
      setStarting(false);
    }
  };

  const headerActions = (
    <>
      <ButtonLink
        to={erpModulePath('operations', 'import-monitor')}
        variant="quiet"
        icon={<ListChecksIcon className="size-3.5" />}
      >
        Import monitor
      </ButtonLink>
      {target && (
        <Btn
          variant="ghost"
          icon={<ArrowLeftIcon className="size-3.5 rtl:-scale-x-100" />}
          disabled={starting}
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
        size="default"
        icon={FileUpIcon}
        eyebrow="Operations"
        title="Import data"
        description="Bring records in from a spreadsheet saved as CSV. Each import is kept in the import history."
        actions={headerActions}
      >
        <ErpStack>
          <ImportStepper current="target" currentRef={stepRef} />
          {targets.length === 0 ? (
            <EmptyState
              icon={<FileUpIcon />}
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
      size="default"
      icon={FileUpIcon}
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

        {step === 'map' && table && plan && (
          <ColumnMapper
            target={target}
            table={table}
            plan={plan}
            fileName={fileName}
            mapping={mapping}
            recalled={recalled}
            missing={missing}
            onMappingChange={(change) => {
              setMapping(change);
              setRecalled([]);
            }}
            onForget={() => {
              forgetRememberedMapping(memoryScope, target.id);
              setMapping(autoMap(table.headers, target.fields));
              setRecalled([]);
            }}
            onAnotherFile={() => guard(reset)}
            onNext={() => {
              saveRememberedMapping(memoryScope, target.id, encodeMapping(table.headers, mapping));
              void checkRows();
            }}
          >
            <MatchChoice
              target={target}
              mapping={mapping}
              choice={match}
              canUpdate={canUpdate}
              onChange={setChoice}
            />
          </ColumnMapper>
        )}

        {step === 'preview' && plan && check && (
          <ImportCheck
            target={target}
            fileName={fileName}
            mapping={mapping}
            plan={plan}
            check={check}
            starting={starting}
            startError={startError}
            onBack={() => {
              checking.current?.abort();
              setCheck(null);
              setFileStep('map');
            }}
            onRetry={() => void checkRows()}
            onStart={() => void start()}
          />
        )}

        {step === 'done' && <ImportOutcome key={runId} id={runId} historyLink onRestart={reset} />}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
