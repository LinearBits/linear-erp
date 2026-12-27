import { useId, useState } from 'react';
import {
  RecordTemplateDialog,
  TemplateGallery,
  type RecordTemplateField,
} from '@linearbits/shared/templates/ui';
import { useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import { DialogHeader, SectionedDialog, useToast } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import {
  WIDGET_ENTITY_OPTIONS,
  WIDGET_PAGE_OPTIONS,
  WIDGET_PERIOD_OPTIONS,
  WIDGET_TYPES_FALLBACK,
  widgetSizeLabel,
} from '../lib/dashboardDesigner';
import {
  presetFromDraft,
  WIDGET_PRESET_CATEGORIES,
  WIDGET_PRESETS,
  type WidgetPreset,
  type WidgetPresetPayload,
} from '../lib/widgetPresets';
import type { WidgetDraft } from '../lib/widgetSpec';
import { WidgetTypePicture } from '../components/WidgetTypePicture';

const typeName = (type: string) =>
  WIDGET_TYPES_FALLBACK.find((option) => option.type === type)?.title ?? humanize(type);
const recordsName = (entity: string) =>
  WIDGET_ENTITY_OPTIONS.find((option) => option.value === entity)?.label ?? humanize(entity);

const LISTS = new Set(['entity-list', 'alert-list']);

function presetFields(payload: WidgetPresetPayload): readonly RecordTemplateField[] {
  const { widgetType, spec, drillDownPage, defaultSize } = payload;
  const period = WIDGET_PERIOD_OPTIONS.find((option) => option.value === spec.period)?.label;
  return [
    {
      key: 'setup',
      label: 'What it shows',
      display: [
        typeName(widgetType),
        recordsName(spec.entity),
        ...(period && !LISTS.has(widgetType) ? [period] : []),
      ].join(', '),
      keep: true,
    },
    { key: 'size', label: 'Size', display: widgetSizeLabel(defaultSize), keep: true },
    {
      key: 'page',
      label: 'Opens this page',
      display:
        WIDGET_PAGE_OPTIONS.find((page) => page.key === drillDownPage)?.label ?? drillDownPage,
      keep: true,
    },
  ];
}

type Editing = Pick<WidgetPreset, 'payload'> & Partial<WidgetPreset>;

/** The ready widgets, the person's own, and keeping the open form as one of them. */
export function useWidgetPresets({
  draft,
  onPick,
}: {
  readonly draft: WidgetDraft;
  readonly onPick: (preset: WidgetPreset) => void;
}) {
  const titleId = useId();
  const toast = useToast();
  const view = useTemplateLibrary<WidgetPresetPayload>('erp', 'dashboard-widgets', WIDGET_PRESETS);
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
          title="Ready widgets"
          description="Picking one fills in the form. You check it and save it yourself."
          onClose={() => setBrowsing(false)}
        />
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          <TemplateGallery
            {...gallery}
            categories={WIDGET_PRESET_CATEGORIES}
            searchLabel="Search ready widgets"
            searchPlaceholder="Overdue, cashier, orders"
            onPick={(preset) => {
              setBrowsing(false);
              view.library.markUsed(preset.id);
              onPick(preset);
            }}
            onEdit={setEditing}
            renderPreview={(preset) => <WidgetTypePicture type={preset.payload.widgetType} />}
            renderMeta={({ payload }) =>
              `${typeName(payload.widgetType)} · ${recordsName(payload.spec.entity)}`
            }
          />
        </div>
      </SectionedDialog>
      <RecordTemplateDialog
        open={editing !== null}
        onClose={() => setEditing(null)}
        noun="widget"
        suggestedTitle={editing?.title}
        fields={editing ? presetFields(editing.payload) : []}
        onSave={({ title, keys }) => {
          if (!editing) return;
          if (!keys.includes('setup')) {
            throw new Error('Keep what it shows. A widget template is made of it.');
          }
          const { id, description, category, tags, payload } = editing;
          const saved = view.library.save<WidgetPresetPayload>({
            title,
            description,
            category,
            tags,
            payload: {
              ...payload,
              title: payload.title || title,
              ...(keys.includes('size') ? {} : { defaultSize: 'md' }),
              ...(keys.includes('page') ? {} : { drillDownPage: 'Reports' }),
            },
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
    open: () => setBrowsing(true),
    saveCurrent: () => {
      const title = draft.title.trim();
      setEditing({ title, payload: presetFromDraft(draft, title) });
    },
  };
}
