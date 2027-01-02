import { useMemo, useState } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  DialogTemplateRail,
  useDialogTabs,
  useToast,
  type DialogTemplateItem,
} from '@linearbits/sdk/ui';
import { shortcutHint } from '@/lib/utils/keyboard';
import { formFields, nounInSentence, type ErpEntitySurface, type ErpRecord } from '@erp/kit/entity';
import { EditPaginationBar } from './EditPaginationBar';
import type { SheetPagination } from './EntityDetailBody';
import { EntityForm } from './EntityForm';
import {
  buildErpFormSections,
  erpEntitySheetSize,
  type ErpFormTabsSummary,
} from './entityFormSections';
import { Sheet } from './Sheet';
import { useRecordTemplates, type RecordTemplate } from './useRecordTemplates';

export interface EntityFormSheetContainerProps {
  readonly open: boolean;
  readonly surface: ErpEntitySurface;
  readonly isCreateForm: boolean;
  readonly record: ErpRecord | null;
  readonly seed: ErpRecord | null | undefined;
  readonly templateId: string | undefined;
  readonly railPickNonce: number;
  readonly onPickRailTemplate: (id: string) => void;
  readonly saving: boolean;
  readonly formId: string;
  readonly formError: string | null;
  readonly formDirtyCount: number;
  readonly pagination: SheetPagination | null;
  readonly onClose: () => void;
  readonly onSetFormDirty: (dirty: boolean, changedCount?: number) => void;
  readonly onSaveForm: (payload: Record<string, unknown>) => Promise<void>;
}

export function EntityFormSheetContainer(props: EntityFormSheetContainerProps) {
  if (!props.open) return null;
  return <EntityFormSheetOpen {...props} />;
}

function EntityFormSheetOpen({
  surface,
  isCreateForm,
  record,
  seed,
  templateId,
  railPickNonce,
  onPickRailTemplate,
  saving,
  formId,
  formError,
  formDirtyCount,
  pagination,
  onClose,
  onSetFormDirty,
  onSaveForm,
}: EntityFormSheetContainerProps) {
  const { push } = useToast();
  const {
    view,
    ranked: surfaceTemplates,
    sharing,
    shareToCompany,
    removeServerTemplate,
  } = useRecordTemplates(surface);
  const [saveTemplateTrigger, setSaveTemplateTrigger] = useState(0);

  const templateById = useMemo(
    () => new Map<string, RecordTemplate>(surfaceTemplates.map((item) => [item.id, item])),
    [surfaceTemplates],
  );

  const templateRailItems: readonly DialogTemplateItem[] = useMemo(
    () =>
      isCreateForm
        ? surfaceTemplates.map((item) => {
            const isShared = item.visibility === 'company';
            const isPersonal = item.visibility === 'private';
            return {
              id: item.id,
              title: item.title,
              description: item.description,
              badge: isShared ? 'SHARED' : isPersonal ? 'SAVED' : item.category,
              badgeTone: isShared ? 'good' : isPersonal ? 'accent' : 'muted',
              category: item.category ?? (isShared ? 'Shared' : isPersonal ? 'Saved' : 'Starter'),
              removable: isShared || isPersonal,
              shareable: isPersonal && !sharing,
            };
          })
        : [],
    [isCreateForm, sharing, surfaceTemplates],
  );

  const handleShareTemplate = (item: DialogTemplateItem) => {
    const match = templateById.get(item.id);
    if (!match) return;
    void shareToCompany(match).then(
      (ok) => {
        if (ok) push(`Shared "${match.title}" with your company.`, 'success');
      },
      () => push(`Could not share "${match.title}".`, 'error'),
    );
  };

  const handleDeleteTemplate = (item: DialogTemplateItem) => {
    const match = templateById.get(item.id);
    if (!match) return;
    if (match.serverId) {
      void removeServerTemplate(match.serverId).then(
        () => push(`Removed "${match.title}" template.`, 'success'),
        () => push(`Could not remove "${match.title}".`, 'error'),
      );
      return;
    }
    view.library.remove(match.id);
    push(`Removed "${match.title}" template.`, 'success');
  };

  const formKey = String(
    record?.id ?? (seed ? 'duplicate' : templateId ? `new:${templateId}:${railPickNonce}` : 'new'),
  );
  const editableFields = useMemo(() => formFields(surface, record === null), [record, surface]);
  const sections = useMemo(
    () => buildErpFormSections(surface, editableFields),
    [editableFields, surface],
  );
  const sheetSize = useMemo(
    () => erpEntitySheetSize(surface, editableFields),
    [editableFields, surface],
  );
  const tabbed = sections.length >= 2;
  const sectionIds = useMemo(
    () => (tabbed ? sections.map((section) => section.id) : ['all']),
    [sections, tabbed],
  );
  const tabs = useDialogTabs(sectionIds, { resetKey: `${surface.id}:${formKey}` });
  const [tabsSummary, setTabsSummary] = useState<ErpFormTabsSummary | null>(null);
  const nextSection = tabs.nextTabId
    ? sections.find((section) => section.id === tabs.nextTabId)
    : undefined;
  const tabItems = useMemo(
    () =>
      tabsSummary?.items ??
      sections.map((section) => ({
        id: section.id,
        label: section.label,
        description: `${section.fields.length} fields`,
      })),
    [sections, tabsSummary],
  );
  const saveLabel = record ? 'Save' : `Create ${nounInSentence(surface.noun)}`;

  const leadingMeta = (
    <div className="flex min-w-0 items-center gap-2">
      {formDirtyCount > 0 && (
        <span className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink2')}>
          <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-warn" />
          <span className="truncate tabular-nums">
            {formDirtyCount} {formDirtyCount === 1 ? 'change' : 'changes'}
          </span>
        </span>
      )}
      <span
        className={cn(chromeText.xs, 'hidden text-ink3 sm:inline-flex sm:items-center sm:gap-1')}
      >
        <kbd className="erp-kbd">{shortcutHint('S')}</kbd>
        <span>to save</span>
      </span>
    </div>
  );

  return (
    <Sheet
      open
      size={sheetSize}
      busy={saving}
      loading={saving}
      onClose={onClose}
      title={
        record
          ? `Edit ${nounInSentence(surface.noun)}`
          : seed
            ? `Duplicate ${nounInSentence(surface.noun)}`
            : `New ${nounInSentence(surface.noun)}`
      }
      subtitle={surface.title}
      headerActions={
        record && pagination ? (
          <EditPaginationBar
            currentIndex={pagination.currentIndex}
            total={pagination.total}
            onPrev={pagination.onPrev}
            onNext={pagination.onNext}
            disabled={saving}
          />
        ) : undefined
      }
      scrollResetKey={tabbed ? tabs.activeTab : undefined}
      tabs={
        tabbed ? (
          <DialogStepTabs
            idPrefix={formId}
            surface="overlay"
            aria-label={`${surface.noun} form sections`}
            items={tabItems}
            value={tabs.activeTab}
            onChange={tabs.setActiveTab}
          />
        ) : undefined
      }
      shortcutHint={tabbed ? null : undefined}
      defaultSideRailOpen={isCreateForm && templateRailItems.length > 0}
      sideRailCount={isCreateForm ? templateRailItems.length : 0}
      sideRail={
        isCreateForm ? (
          <DialogTemplateRail
            title={`${surface.noun} templates`}
            items={templateRailItems}
            activeId={templateId ?? null}
            emptyLabel={`No ${nounInSentence(surface.noun)} templates yet. Fill any fields and save them here for one-click reuse.`}
            onSelect={(item) => onPickRailTemplate(item.id)}
            onShare={handleShareTemplate}
            onDelete={handleDeleteTemplate}
            onSaveCurrent={() => setSaveTemplateTrigger((n) => n + 1)}
            saveCurrentLabel="Save form as template"
          />
        ) : undefined
      }
      footer={
        tabbed ? (
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={nextSection?.label}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            onCancel={onClose}
            leading={leadingMeta}
            formId={formId}
            submitLabel={saveLabel}
            submittingLabel="Saving…"
            submitting={saving}
            allowEarlySubmit={(tabsSummary?.requiredMissing ?? 0) === 0}
          />
        ) : (
          <>
            <div className="me-auto flex min-w-0 items-center gap-2">{leadingMeta}</div>
            <Btn variant="quiet" onClick={onClose} disabled={saving}>
              Cancel
            </Btn>
            <Btn variant="primary" type="submit" form={formId} loading={saving}>
              {saving ? 'Saving…' : saveLabel}
            </Btn>
          </>
        )
      }
    >
      <EntityForm
        key={formKey}
        surface={surface}
        record={record}
        seed={seed}
        templateId={templateId}
        hideInlineTemplates={isCreateForm}
        saveTemplateTrigger={saveTemplateTrigger}
        formId={formId}
        error={formError}
        sections={tabbed ? sections : undefined}
        activeSectionId={tabbed ? tabs.activeTab : undefined}
        onActiveSectionChange={tabbed ? tabs.setActiveTab : undefined}
        onTabsSummaryChange={tabbed ? setTabsSummary : undefined}
        onChangedCountChange={(count) => onSetFormDirty(count > 0, count)}
        onSubmit={(payload) => void onSaveForm(payload)}
      />
    </Sheet>
  );
}
