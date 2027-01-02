import { Suspense, useId, useMemo, useState } from 'react';
import {
  ChevronDownIcon,
  CopyIcon,
  EyeIcon,
  EyeOffIcon,
  LayoutTemplateIcon,
  Link2Icon,
  NetworkIcon,
  PrinterIcon,
  WorkflowIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { type ErpEntityAction, type ErpEntitySurface, type ErpRecord } from '@erp/kit/entity';
import { duplicateSeed } from '@erp/kit/entityViews';
import { ArchivedRibbon } from './ArchivedRibbon';
import { useAutomationAccess } from './automationAccess';
import { CustomFieldsSection } from './CustomFields';
import { AttachmentsPanel } from './AttachmentsPanel';
import { CustomerMessages } from './CustomerMessages';
import { CopyableIdPill } from './DetailRow';
import { EditPaginationBar } from './EditPaginationBar';
import { EInvoiceSection } from './EInvoiceSection';
import { EntityRevisionsPanel } from './EntityRevisions';
import type { FieldValueContext } from './FieldValue';
import { RecordActions, RecordPanels } from './RecordExtensions';
import { RecordActionReview } from './RecordActionReview';
import { RecordProperties } from './RecordProperties';
import { RecordTemplateSave } from './lazyTemplates';
import { SisterDocument } from './SisterDocument';
import { RecordLogicDecisionHints } from './RecordLogicDecisionHints';
import { RelatedRecords } from './RelatedRecords';
import { EntitySmartButtons } from './SmartButtonsBar';
import { buildEntityStatusPipeline, StatusPipeline } from './StatusPipeline';
import type { SheetState } from './useEntityTableParams';
import { writeTextToClipboard } from './CopyButton';

function SheetTool({
  icon: ToolIcon,
  label,
  ariaPressed,
  onClick,
}: {
  readonly icon: LucideIcon;
  readonly label: string;
  readonly ariaPressed?: boolean | undefined;
  readonly onClick: () => void;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      aria-pressed={ariaPressed}
      onClick={onClick}
      className={cn(
        chromeText.xs,
        'inline-flex h-6 items-center gap-1 rounded-[calc(var(--radius)-2px)] px-2 font-medium text-ink2 hover:bg-panel hover:text-ink focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none pointer-coarse:h-11',
      )}
    >
      <ToolIcon aria-hidden="true" className="size-3" />
      {label}
    </button>
  );
}

const SHEET_EXTRAS_KEY = 'lb:erp-sheet-extras';

function readSheetExtrasOpen(): boolean {
  try {
    return typeof window !== 'undefined' && window.localStorage.getItem(SHEET_EXTRAS_KEY) === '1';
  } catch {
    return false;
  }
}

/** The document addresses some records carry (`attachments`), web addresses only. */
function linkedDocuments(record: ErpRecord): readonly string[] {
  const urls = record['attachments'];
  if (!Array.isArray(urls)) return [];
  return urls.filter(
    (u): u is string => typeof u === 'string' && /^(https?:\/\/|\/(?!\/))/i.test(u.trim()),
  );
}

export interface SheetPagination {
  readonly currentIndex: number;
  readonly total: number;
  readonly onPrev: () => void;
  readonly onNext: () => void;
}

/**
 * Detail drawer body for any entity surface: archived/voided ribbon, Odoo-style
 * interactive status pipeline, top-of-sheet smart buttons, prev/next stepper,
 * quick tools, formatted fields, related records, and revision trail.
 */
export function EntityDetailBody({
  surface,
  openRecord,
  fullRecordHasData,
  recordLoading,
  mayCreateInForm,
  context,
  eligibleActions,
  busyAction,
  pagination,
  recordTitle,
  onClearRecordParam,
  onSetFormDirty,
  onSetSheet,
  onStartAction,
  onSetAutomationsTarget,
}: {
  readonly surface: ErpEntitySurface;
  readonly openRecord: ErpRecord;
  readonly fullRecordHasData: boolean;
  readonly recordLoading: boolean;
  readonly mayCreateInForm: boolean;
  readonly context: FieldValueContext;
  readonly eligibleActions: readonly ErpEntityAction[];
  readonly busyAction: string | null;
  readonly pagination: SheetPagination | null;
  readonly recordTitle: (record: ErpRecord) => string;
  readonly onClearRecordParam: () => void;
  readonly onSetFormDirty: (dirty: boolean, count?: number) => void;
  readonly onSetSheet: (state: SheetState) => void;
  readonly onStartAction?:
    | ((record: ErpRecord, action: ErpEntityAction, preview?: boolean) => void)
    | undefined;
  readonly onSetAutomationsTarget: (
    target: {
      readonly recordId?: string | undefined;
      readonly recordLabel?: string | undefined;
      readonly record?: ErpRecord | undefined;
    } | null,
  ) => void;
}) {
  const toast = useToast();
  const automationAccess = useAutomationAccess();
  const relatedId = useId();
  const [keeping, setKeeping] = useState(false);
  const [showExtras, setShowExtras] = useState<boolean>(readSheetExtrasOpen);
  const toggleExtras = () => {
    const next = !showExtras;
    setShowExtras(next);
    try {
      window.localStorage.setItem(SHEET_EXTRAS_KEY, next ? '1' : '0');
    } catch {
      // Ignore storage restrictions
    }
  };

  // A record with no edit form (a confirmed order, an issued bill) still takes the company's own fields.
  const ownFieldsApart = !surface.allowEdit;
  const properties = useMemo<ErpEntitySurface>(
    () =>
      ownFieldsApart
        ? { ...surface, fields: surface.fields.filter((field) => !isCustomFieldKey(field.key)) }
        : surface,
    [ownFieldsApart, surface],
  );

  const pipeline = !recordLoading
    ? buildEntityStatusPipeline({
        surface,
        record: openRecord,
        eligibleActions,
        busy: busyAction !== null,
        onStartAction,
      })
    : null;

  return (
    <>
      <div className="erp-sheet-tools -mt-1 mb-2 flex flex-wrap items-center justify-between gap-1.5">
        <div className="inline-flex flex-wrap items-center gap-0.5 rounded-lg border border-edge/70 bg-panel2/55 p-0.5">
          <SheetTool
            icon={Link2Icon}
            label="Copy link"
            onClick={() => {
              void writeTextToClipboard(window.location.href).then((ok) =>
                ok
                  ? toast.push('Link copied', 'success')
                  : toast.push('Could not copy the link.', 'error'),
              );
            }}
          />
          {mayCreateInForm && fullRecordHasData && (
            <SheetTool
              icon={CopyIcon}
              label="Duplicate"
              onClick={() => {
                const seed = duplicateSeed(surface, openRecord);
                onClearRecordParam();
                onSetFormDirty(false, 0);
                onSetSheet({ kind: 'form', record: null, seed });
              }}
            />
          )}
          {mayCreateInForm && fullRecordHasData && (
            <SheetTool
              icon={LayoutTemplateIcon}
              label="Save as template"
              onClick={() => setKeeping(true)}
            />
          )}
          <SheetTool icon={PrinterIcon} label="Print" onClick={() => window.print()} />
          {typeof openRecord.id === 'string' && automationAccess.any && (
            <SheetTool
              icon={WorkflowIcon}
              label="Automations"
              onClick={() =>
                onSetAutomationsTarget({
                  recordId: String(openRecord.id),
                  recordLabel: recordTitle(openRecord),
                  record: openRecord,
                })
              }
            />
          )}
          <SheetTool
            icon={showExtras ? EyeOffIcon : EyeIcon}
            label={showExtras ? 'Hide related' : 'Related'}
            ariaPressed={showExtras}
            onClick={toggleExtras}
          />
        </div>
        {typeof openRecord.id === 'string' && !recordLoading && (
          <CopyableIdPill id={openRecord.id} />
        )}
        {pagination && (
          <EditPaginationBar
            currentIndex={pagination.currentIndex}
            total={pagination.total}
            onPrev={pagination.onPrev}
            onNext={pagination.onNext}
            disabled={busyAction !== null}
          />
        )}
      </div>

      {!recordLoading && (
        <ArchivedRibbon record={openRecord} statusField={surface.statusField ?? 'status'} />
      )}

      {pipeline && (
        <StatusPipeline
          steps={pipeline.steps}
          currentStep={pipeline.current}
          label={`${surface.noun} status progression`}
        />
      )}

      {!recordLoading && (
        <RecordLogicDecisionHints record={openRecord} entity={surface.entity} className="mb-2.5" />
      )}

      {typeof openRecord.id === 'string' && !recordLoading && (
        <>
          <EntitySmartButtons entity={surface.entity} id={openRecord.id} />
          <div className="mb-2 flex flex-wrap gap-1.5 empty:hidden">
            <RecordActions entity={surface.entity} record={openRecord} />
          </div>
        </>
      )}

      {fullRecordHasData && !recordLoading && !!onStartAction && eligibleActions.length > 0 && (
        <RecordActionReview
          key={`action-review-${openRecord.id}`}
          title={recordTitle(openRecord)}
          actions={eligibleActions}
          busy={busyAction !== null}
          onPreview={(action) => onStartAction(openRecord, action, true)}
        />
      )}
      <RecordProperties
        key={`props-${openRecord.id}`}
        surface={properties}
        record={openRecord}
        context={context}
        loading={recordLoading}
      />

      {ownFieldsApart && !recordLoading && (
        <CustomFieldsSection
          entity={surface.entity}
          record={openRecord}
          permission={`${surface.resource}:edit`}
          className="mt-2"
        />
      )}

      {!recordLoading && (
        <RecordPanels entity={surface.entity} record={openRecord} tabs className="mt-2" />
      )}

      {surface.entity === 'Invoice' && typeof openRecord.id === 'string' && !recordLoading && (
        <>
          <SisterDocument
            id={openRecord.id}
            credit={String(openRecord['invoice_type'] ?? '').includes('credit')}
            className="mt-2"
          />
          <EInvoiceSection
            id={openRecord.id}
            type={String(openRecord['invoice_type'] ?? '')}
            status={String(openRecord['status'] ?? '')}
            customerId={String(openRecord['customer_id'] ?? '')}
            className="mt-2"
          />
        </>
      )}

      {typeof openRecord.id === 'string' && !recordLoading && (
        <CustomerMessages entity={surface.entity} id={openRecord.id} />
      )}

      {typeof openRecord.id === 'string' && !recordLoading && (
        <div className="mt-2 space-y-1.5 border-t border-edge/60 pt-2">
          <AttachmentsPanel
            key={`files-${openRecord.id}`}
            entity={surface.entity}
            recordId={openRecord.id}
            links={linkedDocuments(openRecord)}
            onChanged={() => invalidateErpResources(`entity:${surface.entity}:`)}
            {...(surface.entity === 'Expense' && {
              title: 'Receipts',
              kind: 'receipt',
              addLabel: 'Add receipt',
              emptyText: 'No receipt is kept with this expense yet.',
            })}
          />
          <div>
            <button
              tabIndex={0}
              type="button"
              onClick={toggleExtras}
              aria-expanded={showExtras}
              aria-controls={showExtras ? relatedId : undefined}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex w-full items-center justify-between gap-2 rounded-lg border border-edge/70 bg-panel2/45 px-2.5 py-1 font-medium text-ink2 transition-colors hover:border-[var(--eh-line)] hover:text-ink pointer-coarse:min-h-11',
              )}
            >
              <span className="inline-flex items-center gap-1.5">
                <NetworkIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
                <span>Related records</span>
              </span>
              <ChevronDownIcon
                aria-hidden="true"
                className={cn(
                  'size-3.5 transition-transform motion-reduce:transition-none',
                  !showExtras && '-rotate-90',
                )}
              />
            </button>
            {showExtras && (
              <div id={relatedId} className="mt-1.5">
                <RelatedRecords entity={surface.entity} id={openRecord.id} />
              </div>
            )}
          </div>
          <EntityRevisionsPanel
            key={`revisions-${openRecord.id}`}
            entity={surface.entity}
            recordId={openRecord.id}
          />
        </div>
      )}
      {keeping && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading template saver…
            </span>
          }
        >
          <RecordTemplateSave
            surface={surface}
            record={openRecord}
            onClose={() => setKeeping(false)}
          />
        </Suspense>
      )}
    </>
  );
}
