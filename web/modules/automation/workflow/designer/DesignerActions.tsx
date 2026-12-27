import { useEffect, useRef, type MouseEventHandler, type ReactNode } from 'react';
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
import { Btn, Chip, chromeText, cn, Notice } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { focusLost } from '@erp/components/focusRescue';
import { erpModulePath } from '@erp/erpPaths';
import { EnabledSwitch } from '../components/EnabledSwitch';
import { isApplePlatform } from '../components/keys';
import { saveState } from './canvasHelpers';

/** The designer's header: where to go, history, the save state, the switch, test and save. */
export function DesignerActions({
  workflowId,
  editable,
  conflict,
  dirty,
  saving,
  publishing,
  publishedRevisionNumber,
  hasUnpublishedChanges,
  pendingRevisionId,
  canSave,
  canUndo,
  canRedo,
  enabled,
  toggling,
  mayRun,
  startingTest,
  onRevisions,
  onUndo,
  onRedo,
  onToggle,
  onTest,
  onSave,
  onPublish,
  leaveVia,
  saveTemplate,
}: {
  readonly workflowId: string;
  readonly editable: boolean;
  readonly conflict: boolean;
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly publishing?: boolean | undefined;
  readonly publishedRevisionNumber?: number | undefined;
  readonly hasUnpublishedChanges?: boolean | undefined;
  readonly pendingRevisionId?: string | undefined;
  readonly canSave: boolean;
  readonly canUndo: boolean;
  readonly canRedo: boolean;
  readonly enabled: boolean;
  readonly toggling: boolean;
  readonly mayRun: boolean;
  readonly startingTest: boolean;
  readonly onRevisions: () => void;
  readonly onUndo: () => void;
  readonly onRedo: () => void;
  readonly onToggle: (next: boolean) => void;
  readonly onTest: () => void;
  readonly onSave: () => void;
  readonly onPublish?: (() => void) | undefined;
  /** Click handler for a link out of the designer (asks first while there are unsaved changes). */
  readonly leaveVia: (to: string) => MouseEventHandler<HTMLAnchorElement>;
  /** Shown to people who may create workflows, once there is a step to keep. */
  readonly saveTemplate?: ReactNode;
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
        onClick={leaveVia(runsPath)}
      >
        View runs
      </ButtonLink>
      <Btn
        variant="quiet"
        icon={<HistoryIcon aria-hidden="true" className="size-3.5" />}
        onClick={onRevisions}
      >
        Revisions
      </Btn>
      {saveTemplate}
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
        {pendingRevisionId ? (
          <Chip tone="warn" icon={null}>
            Pending approval
          </Chip>
        ) : (publishedRevisionNumber ?? 0) > 0 ? (
          <Chip tone={hasUnpublishedChanges || dirty ? 'warn' : 'good'} icon={null}>
            {hasUnpublishedChanges || dirty
              ? `v${publishedRevisionNumber} live · draft edits`
              : `Published v${publishedRevisionNumber}`}
          </Chip>
        ) : (
          <Chip tone="default" icon={null}>
            Draft
          </Chip>
        )}
        {state === 'saved' ? (
          <span className={cn(chromeText.xs, 'text-ink3')}>All changes saved</span>
        ) : (
          <Chip tone={SAVE_STATE_TONE[state]} icon={null}>
            {SAVE_STATE_LABEL[state]}
          </Chip>
        )}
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
          loading={startingTest}
          icon={<FlaskConicalIcon aria-hidden="true" className="size-3.5" />}
          disabled={(saving && !startingTest) || conflict || (dirty && !editable)}
          title="Runs the saved version now, whether the workflow is on or off. Test runs stay out of the run history."
          onClick={onTest}
        >
          {startingTest ? 'Starting…' : dirty ? 'Save and test' : 'Test run'}
        </Btn>
      )}
      {editable && (
        <>
          <Btn
            variant={onPublish ? 'ghost' : 'primary'}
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
              loading={Boolean(publishing)}
              icon={<RocketIcon aria-hidden="true" className="size-3.5" />}
              disabled={conflict || saving || Boolean(publishing)}
              title="Checks the workflow, then makes this version the one that runs."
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

/**
 * Under the header once another save overtook this one: saving stays off until
 * a reload. Focus that the conflict stranded (Save, Save and test, or the
 * switch, now disabled) moves to the reload.
 */
export function ConflictNotice({ onReload }: { readonly onReload: () => void }) {
  const reloadRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (focusLost() || document.activeElement?.matches(':disabled')) reloadRef.current?.focus();
  }, []);
  return (
    <div className="border-b border-edge p-2">
      <Notice
        compact
        badge="Conflict"
        badgeTone="warning"
        title="Someone else saved this workflow since you opened it"
        description="Saving now would overwrite their changes, so saving is off. Reload to see their version; your unsaved changes here are discarded."
        actions={
          <Btn ref={reloadRef} variant="primary" size="xs" onClick={onReload}>
            Reload their version
          </Btn>
        }
      />
    </div>
  );
}

const SAVE_STATE_TONE = { 'view-only': 'default', conflict: 'bad', dirty: 'warn' } as const;
const SAVE_STATE_LABEL = {
  'view-only': 'View only',
  conflict: 'Out of date',
  dirty: 'Unsaved changes',
} as const;
