import { useId, useState } from 'react';
import {
  RecordTemplateDialog,
  TemplateGallery,
  type RecordTemplateField,
} from '@linearbits/shared/templates/ui';
import { useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import { chromeText, cn, DialogHeader, SectionedDialog, useToast } from '@linearbits/sdk/ui';
import { periodOptions, type ReportChoice, type ScheduleDraft } from '../lib/schedules';
import {
  presetFromDraft,
  presetsFor,
  presetWhen,
  SCHEDULE_PRESET_CATEGORIES,
  SCHEDULE_PRESETS,
  type SchedulePreset,
  type SchedulePresetPayload,
} from '../lib/schedulePresets';

function covers(payload: SchedulePresetPayload, reports: readonly ReportChoice[]): string {
  const report = reports.find((choice) => choice.id === payload.report);
  return (
    periodOptions(report?.days).find((option) => option.value === payload.period)?.label ??
    'How things stand when it is sent'
  );
}

function presetFields(
  payload: SchedulePresetPayload,
  reports: readonly ReportChoice[],
): readonly RecordTemplateField[] {
  const title = reports.find((report) => report.id === payload.report)?.title ?? payload.report;
  return [
    {
      key: 'report',
      label: 'Report',
      display: `${title}: ${covers(payload, reports)}`,
      keep: true,
    },
    { key: 'when', label: 'When', display: presetWhen(payload), keep: true },
    ...(payload.name
      ? [{ key: 'name', label: 'Email subject', display: payload.name, keep: true }]
      : []),
  ];
}

type Editing = Pick<SchedulePreset, 'payload'> & Partial<SchedulePreset>;

/** The ready schedules, the person's own, and keeping an open form as one of them. */
export function useSchedulePresets({
  reports,
  onPick,
}: {
  readonly reports: readonly ReportChoice[];
  readonly onPick: (preset: SchedulePreset) => void;
}) {
  const titleId = useId();
  const toast = useToast();
  const view = useTemplateLibrary<SchedulePresetPayload>(
    'erp',
    'report-schedules',
    SCHEDULE_PRESETS,
  );
  const gallery = useTemplateGalleryActions(view);
  const [browsing, setBrowsing] = useState(false);
  const [editing, setEditing] = useState<Editing | null>(null);

  const dialogs = (
    <>
      <SectionedDialog
        open={browsing}
        onClose={() => setBrowsing(false)}
        size="xlarge"
        labelledBy={titleId}
      >
        <DialogHeader
          id={titleId}
          title="Ready schedules"
          description="Picking one fills in the form. You add who gets it, and nothing is sent before you save."
          onClose={() => setBrowsing(false)}
        />
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          <TemplateGallery
            {...gallery}
            templates={presetsFor(view.templates, reports)}
            categories={SCHEDULE_PRESET_CATEGORIES}
            searchLabel="Search ready schedules"
            searchPlaceholder="Sales, tax, Monday"
            onPick={(preset) => {
              setBrowsing(false);
              view.library.markUsed(preset.id);
              onPick(preset);
            }}
            onEdit={setEditing}
            renderPreview={({ payload }) => (
              <span
                className={cn(
                  chromeText.xs,
                  'flex flex-col gap-0.5 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2 text-ink2',
                )}
              >
                <span className="font-medium text-ink">{presetWhen(payload)}</span>
                <span>{covers(payload, reports)}</span>
              </span>
            )}
          />
        </div>
      </SectionedDialog>
      <RecordTemplateDialog
        open={editing !== null}
        onClose={() => setEditing(null)}
        noun="schedule"
        suggestedTitle={editing?.title}
        fields={editing ? presetFields(editing.payload, reports) : []}
        onSave={({ title, keys }) => {
          if (!editing) return;
          if (!keys.includes('report') || !keys.includes('when')) {
            throw new Error('Keep the report and when it goes. A schedule is made of both.');
          }
          const { id, description, category, tags, payload } = editing;
          const saved = view.library.save<SchedulePresetPayload>({
            title,
            description,
            category,
            tags,
            payload: keys.includes('name') ? payload : { ...payload, name: '' },
            ...(id ? { id } : {}),
          });
          toast.push(
            id ? `Changed “${saved.title}”` : `Saved “${saved.title}” to your templates`,
            'success',
          );
        }}
      />
    </>
  );

  return {
    dialogs,
    /** At least one template fits the reports this person may send. */
    any: presetsFor(view.templates, reports).length > 0,
    open: () => setBrowsing(true),
    keep: (draft: ScheduleDraft) =>
      setEditing({ title: draft.name.trim(), payload: presetFromDraft(draft) }),
  };
}
