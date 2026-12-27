import type { MouseEventHandler } from 'react';
import {
  ActivityIcon,
  ArrowLeftIcon,
  FlaskConicalIcon,
  HistoryIcon,
  Redo2Icon,
  RocketIcon,
  SaveIcon,
  Undo2Icon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { erpModulePath } from '@erp/erpPaths';
import { EnabledSwitch } from '../components/EnabledSwitch';
import { isApplePlatform } from '../components/keys';
import type { PublicationWords } from '../lib/publication';
import { saveState } from './canvasHelpers';

/**
 * The designer's header: where to go, history, the save state, the switch, test and save.
 * What changes its words keeps its width, so the canvas does not move while somebody edits.
 */
export function DesignerActions({
  workflowId,
  editable,
  conflict,
  dirty,
  saving,
  publishing,
  runs,
  pending,
  canSave,
  canUndo,
  canRedo,
  enabled,
  toggling,
  mayRun,
  startingTest,
  onVersions,
  onUndo,
  onRedo,
  onToggle,
  onTest,
  onSave,
  onPublish,
  leaveVia,
}: {
  readonly workflowId: string;
  readonly editable: boolean;
  readonly conflict: boolean;
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly publishing: boolean;
  /** What of the workflow runs now. */
  readonly runs: PublicationWords;
  /** A version waits for somebody to approve it. */
  readonly pending: boolean;
  readonly canSave: boolean;
  readonly canUndo: boolean;
  readonly canRedo: boolean;
  readonly enabled: boolean;
  readonly toggling: boolean;
  readonly mayRun: boolean;
  readonly startingTest: boolean;
  readonly onVersions: () => void;
  readonly onUndo: () => void;
  readonly onRedo: () => void;
  readonly onToggle: (next: boolean) => void;
  readonly onTest: () => void;
  readonly onSave: () => void;
  /** Absent for somebody who may not publish. */
  readonly onPublish?: (() => void) | undefined;
  /** Click handler for a link out of the designer (asks first while there are unsaved changes). */
  readonly leaveVia: (to: string) => MouseEventHandler<HTMLAnchorElement>;
}) {
  const state = saveState({ editable, conflict, dirty });
  const apple = isApplePlatform();
  const listPath = erpModulePath('workflow');
  const runsPath = `${erpModulePath('workflow', 'executions')}?workflow=${encodeURIComponent(workflowId)}&test=1`;
  return (
    <>
      <ButtonLink
        to={listPath}
        variant="quiet"
        icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
        onClick={leaveVia(listPath)}
      >
        All workflows
      </ButtonLink>
      <ButtonLink
        to={runsPath}
        variant="quiet"
        icon={<ActivityIcon aria-hidden="true" className="size-3.5" />}
        title="View runs"
        onClick={leaveVia(runsPath)}
      >
        <span className="max-xl:sr-only">View runs</span>
      </ButtonLink>
      <Btn
        variant="quiet"
        icon={<HistoryIcon aria-hidden="true" className="size-3.5" />}
        title="Versions"
        onClick={onVersions}
      >
        <span className="max-xl:sr-only">Versions</span>
      </Btn>
      {editable && (
        <>
          <Btn
            variant="quiet"
            aria-label="Undo"
            aria-keyshortcuts={apple ? 'Meta+Z' : 'Control+Z'}
            title={apple ? 'Undo (⌘Z)' : 'Undo (Ctrl+Z)'}
            disabled={!canUndo}
            icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
            onClick={onUndo}
          />
          <Btn
            variant="quiet"
            aria-label="Redo"
            aria-keyshortcuts={apple ? 'Shift+Meta+Z' : 'Shift+Control+Z'}
            title={apple ? 'Redo (⇧⌘Z)' : 'Redo (Ctrl+Shift+Z)'}
            disabled={!canRedo}
            icon={<Redo2Icon aria-hidden="true" className="size-3.5" />}
            onClick={onRedo}
          />
        </>
      )}
      <span aria-live="polite" className="flex items-center gap-1.5">
        {pending ? (
          <button
            tabIndex={0}
            type="button"
            title={runs.detail}
            aria-label={`${runs.label}. See the version`}
            onClick={onVersions}
            className={cn(focusRing, 'rounded-full')}
          >
            <Chip tone={runs.tone} icon={null}>
              {runs.label}
            </Chip>
          </button>
        ) : (
          <span title={runs.detail || undefined}>
            <Chip tone={runs.tone} icon={null}>
              {runs.label}
            </Chip>
          </span>
        )}
        <span className="inline-flex min-w-[7.9rem] justify-center">
          {state === 'saved' ? (
            <span className={cn(chromeText.xs, 'text-ink3')}>All changes saved</span>
          ) : (
            <Chip tone={SAVE_STATE_TONE[state]} icon={null}>
              {SAVE_STATE_LABEL[state]}
            </Chip>
          )}
        </span>
      </span>
      <EnabledSwitch
        enabled={enabled}
        busy={toggling}
        disabled={!editable || conflict}
        label={enabled ? 'Turn the workflow off' : 'Turn the workflow on'}
        showText
        onChange={onToggle}
      />
      {mayRun && (
        <Btn
          variant="ghost"
          className="min-w-[7.9rem]"
          loading={startingTest}
          icon={<FlaskConicalIcon aria-hidden="true" className="size-3.5" />}
          disabled={(saving && !startingTest) || conflict || (dirty && !editable)}
          title="Runs the steps now, whether the workflow is on or off. Messages are sent and records change."
          onClick={onTest}
        >
          {startingTest ? 'Starting…' : dirty ? 'Save and test' : 'Test run'}
        </Btn>
      )}
      {editable && (
        <>
          <Btn
            variant={onPublish ? 'ghost' : 'primary'}
            className="min-w-[6.8rem]"
            loading={saving}
            icon={<SaveIcon aria-hidden="true" className="size-3.5" />}
            disabled={!canSave && !saving}
            onClick={onSave}
          >
            {saving ? 'Saving…' : 'Save draft'}
          </Btn>
          {onPublish && (
            <Btn
              variant="primary"
              className="min-w-[7.2rem]"
              loading={publishing}
              icon={<RocketIcon aria-hidden="true" className="size-3.5" />}
              disabled={conflict || saving || publishing || pending}
              title={
                pending
                  ? 'A version already waits for approval. You can publish again once it is decided on.'
                  : 'Checks the workflow, then makes this version the one that runs.'
              }
              onClick={onPublish}
            >
              {publishing ? 'Publishing…' : 'Publish'}
            </Btn>
          )}
        </>
      )}
    </>
  );
}

const SAVE_STATE_TONE = { 'view-only': 'default', conflict: 'bad', dirty: 'warn' } as const;
const SAVE_STATE_LABEL = {
  'view-only': 'View only',
  conflict: 'Out of date',
  dirty: 'Unsaved changes',
} as const;
