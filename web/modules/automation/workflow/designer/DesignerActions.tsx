import type { MouseEventHandler, ReactNode } from 'react';
import {
  ActivityIcon,
  ArrowLeftIcon,
  DownloadIcon,
  FlaskConicalIcon,
  HistoryIcon,
  MoreHorizontalIcon,
  Redo2Icon,
  RocketIcon,
  SaveIcon,
  Undo2Icon,
  UploadIcon,
} from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpMenu } from '@erp/components/ErpMenu';
import { erpModulePath } from '@erp/erpPaths';
import { EnabledSwitch } from '../components/EnabledSwitch';
import { isApplePlatform } from '../components/keys';

/**
 * Compact single-row designer header: keeps primary actions visible and tucks
 * secondary actions (Runs, Export/Import JSON, Save template) into `•••`.
 */
export function DesignerActions({
  workflowId,
  editable,
  conflict,
  dirty,
  saving,
  publishing,
  pending,
  needsApproval,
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
  onExportJson,
  onImportJson,
  leaveVia,
  saveTemplate,
}: {
  readonly workflowId: string;
  readonly editable: boolean;
  readonly conflict: boolean;
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly publishing: boolean;
  readonly pending: boolean;
  readonly needsApproval: boolean;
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
  readonly onPublish?: (() => void) | undefined;
  readonly onExportJson?: (() => void) | undefined;
  readonly onImportJson?: (() => void) | undefined;
  readonly leaveVia: (to: string) => MouseEventHandler<HTMLAnchorElement>;
  readonly saveTemplate?: ReactNode;
}) {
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
      <Btn
        variant="quiet"
        icon={<HistoryIcon aria-hidden="true" className="size-3.5" />}
        title="Versions"
        onClick={onVersions}
      >
        <span className="max-[100rem]:sr-only">Versions</span>
      </Btn>
      {(onExportJson || onImportJson || saveTemplate) && (
        <ErpMenu
          label="More workflow actions"
          align="end"
          icon={<MoreHorizontalIcon className="size-3.5" aria-hidden="true" />}
        >
          {(close) => (
            <div className="flex min-w-44 flex-col">
              <ButtonLink
                to={runsPath}
                size="sm"
                variant="quiet"
                className="justify-start"
                icon={<ActivityIcon aria-hidden="true" className="size-3.5" />}
                onClick={(event) => {
                  close();
                  leaveVia(runsPath)(event);
                }}
              >
                View runs
              </ButtonLink>
              {onExportJson && (
                <Btn
                  size="sm"
                  variant="quiet"
                  className="justify-start"
                  icon={<DownloadIcon aria-hidden="true" className="size-3.5" />}
                  onClick={() => {
                    close();
                    onExportJson();
                  }}
                >
                  Export JSON
                </Btn>
              )}
              {editable && onImportJson && (
                <Btn
                  size="sm"
                  variant="quiet"
                  className="justify-start"
                  icon={<UploadIcon aria-hidden="true" className="size-3.5" />}
                  onClick={() => {
                    close();
                    onImportJson();
                  }}
                >
                  Import JSON…
                </Btn>
              )}
              {saveTemplate && (
                <div className="border-t border-edge pt-1 mt-1" onClick={close}>
                  {saveTemplate}
                </div>
              )}
            </div>
          )}
        </ErpMenu>
      )}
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
      <EnabledSwitch
        enabled={enabled}
        busy={toggling}
        disabled={!editable || conflict}
        label="The workflow runs by itself"
        showText
        onChange={onToggle}
      />
      {mayRun && (
        <Btn
          variant="ghost"
          className="md:min-w-[7.5rem]"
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
            className="md:min-w-[6.5rem]"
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
              className={needsApproval ? 'md:min-w-[10.5rem]' : 'md:min-w-[6.8rem]'}
              loading={publishing}
              icon={<RocketIcon aria-hidden="true" className="size-3.5" />}
              disabled={conflict || saving || publishing || pending}
              title={
                pending
                  ? 'A version already waits for approval. You can publish again once it is decided on.'
                  : needsApproval
                    ? 'Checks the workflow, then asks somebody else to approve this version. It runs once they do.'
                    : 'Checks the workflow, then makes this version the one that runs.'
              }
              onClick={onPublish}
            >
              {needsApproval
                ? publishing
                  ? 'Sending…'
                  : 'Send for approval'
                : publishing
                  ? 'Publishing…'
                  : 'Publish'}
            </Btn>
          )}
        </>
      )}
    </>
  );
}
