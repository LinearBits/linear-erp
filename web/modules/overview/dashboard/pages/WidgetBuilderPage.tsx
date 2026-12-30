import { useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowLeftIcon,
  BookmarkPlusIcon,
  LayoutTemplateIcon,
  PlayIcon,
  SaveIcon,
  SearchXIcon,
  Wand2Icon,
} from 'lucide-react';
import {
  announce,
  Btn,
  EmptyState,
  Field,
  SkeletonText,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { entityNoun, humanize, startCase } from '@erp/kit/entity';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompanyId, useErpSession } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { entityFieldsIn, useRegisteredModules } from '@erp/components/registryContext';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import {
  DASHBOARD_SURFACE_CHOICES,
  designerPath,
  WIDGET_ENTITY_OPTIONS,
  WIDGET_PAGE_OPTIONS,
  WIDGET_SIZE_CHOICES,
  WIDGET_TYPES_FALLBACK,
  isNavigationWidgetType,
  listRemoteWidgetInstances,
  listRemoteWidgetTypes,
  moduleCodeForSurface,
  queryRemoteWidgetData,
  saveRemoteWidgetInstance,
} from '../lib/dashboardDesigner';
import {
  buildWidgetConfig,
  draftFromInstance,
  isLimitUnset,
  newWidgetDraft,
  sameDraft,
  withEntity,
  type WidgetDraft,
  type WidgetSpec,
} from '../lib/widgetSpec';
import { draftFromPreset, widgetPreset, type WidgetPreset } from '../lib/widgetPresets';
import { JsonBlock } from '../components/JsonBlock';
import { SelectField, type SelectChoice } from '../components/SelectField';
import { WidgetSourceFields } from '../components/WidgetSourceFields';
import { useWidgetPresets } from '../hooks/useWidgetPresets';

const PAGE_CHOICES: readonly SelectChoice[] = WIDGET_PAGE_OPTIONS.map((page) => ({
  value: page.key,
  label: page.label,
}));

const PREVIEW_PREF = 'inspector';

function PreviewInspector({
  config,
  result,
  error,
  onRetry,
}: {
  readonly config: Readonly<Record<string, unknown>>;
  readonly result: unknown;
  readonly error: string | null;
  readonly onRetry: () => void;
}) {
  return (
    <ErpStack className="p-[var(--erp-panel-pad,0.75rem)]">
      {error && (
        <LoadFailed title="Could not preview this widget" error={error} onRetry={onRetry} bare />
      )}
      <JsonBlock label="Settings that will be saved" className="max-h-52">
        {JSON.stringify(config, null, 2)}
      </JsonBlock>
      <JsonBlock label="What it reads now">
        {result === null
          ? 'Choose Preview to see what this widget reads from your records.'
          : JSON.stringify(result, null, 2)}
      </JsonBlock>
    </ErpStack>
  );
}

export default function WidgetBuilderPage() {
  const [instanceParam] = useQueryParam('instance', '');
  const [copyParam] = useQueryParam('copy', '');
  const [surfaceParam] = useQueryParam('dashboard', '');
  const [typeParam] = useQueryParam('type', '');
  const [presetParam] = useQueryParam('preset', '');
  const session = useErpSession();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const companyId = useErpCompanyId();

  const instanceId = instanceParam.trim() || undefined;
  const sourceId = instanceId || copyParam.trim() || undefined;
  const fromSurface = surfaceParam.trim() || 'main';
  return (
    <WidgetForm
      key={JSON.stringify([
        tenantId,
        companyId,
        fromSurface,
        instanceId,
        sourceId,
        typeParam,
        presetParam,
      ])}
      instanceId={instanceId}
      sourceId={sourceId}
      fromSurface={fromSurface}
      typeParam={typeParam}
      presetParam={presetParam}
      tenantId={tenantId}
      companyId={companyId}
    />
  );
}

function WidgetForm({
  instanceId,
  sourceId,
  fromSurface,
  typeParam,
  presetParam,
  tenantId,
  companyId,
}: {
  readonly instanceId: string | undefined;
  readonly sourceId: string | undefined;
  readonly fromSurface: string;
  readonly typeParam: string;
  readonly presetParam: string;
  readonly tenantId: string;
  readonly companyId: string | undefined;
}) {
  const navigate = useNavigate();
  const modules = useRegisteredModules();
  const can = useErpCan();
  const toast = useToast();
  const canConfigure = can('settings:configure');
  const [draft, setDraft] = useState<WidgetDraft>(() => {
    const blank = newWidgetDraft(fromSurface, typeParam.trim() || 'kpi-metric');
    const ready = sourceId ? undefined : widgetPreset(presetParam.trim());
    return ready ? draftFromPreset(ready.payload, blank) : blank;
  });
  const [baseline, setBaseline] = useState(draft);
  const [hydratedId, setHydratedId] = useState<string | null>(null);
  const { dashboardKey, widgetType, title, spec, drillDownPage, defaultSize, visibleDefault } =
    draft;

  const [busy, setBusy] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [previewResult, setPreviewResult] = useState<unknown>(null);
  const [previewError, setPreviewError] = useState<string | null>(null);
  const [previewing, setPreviewing] = useState(false);
  const previewRequest = useRef(0);
  const [previewOpen, setPreviewOpen] = useScreenPref<boolean>(PREVIEW_PREF, true);
  const source = useRef<HTMLDivElement>(null);
  /** How often an unfinished limit was held back; each time the form points at it again. */
  const [limitAsked, setLimitAsked] = useState(0);
  useEffect(() => {
    if (limitAsked > 0) focusFirstInvalid(source.current, { ariaOnly: true });
  }, [limitAsked]);

  const moduleCode = moduleCodeForSurface(dashboardKey);
  const typesRes = useErpResource(
    tenantId ? `dashboard:builder:types:${tenantId}:${moduleCode ?? 'all'}` : null,
    (signal) => listRemoteWidgetTypes(tenantId, moduleCode, signal),
  );
  const poolRes = useErpResource(
    tenantId && sourceId
      ? `dashboard:builder:pool:${tenantId}:${companyId ?? ''}:${fromSurface}`
      : null,
    (signal) => listRemoteWidgetInstances(tenantId, companyId, fromSurface, signal),
  );

  const saved =
    sourceId && hydratedId !== sourceId
      ? poolRes.data?.find(
          (item) => item.id === sourceId && (item.company_id ?? '') === (companyId ?? ''),
        )
      : undefined;
  if (sourceId && saved) {
    const original = draftFromInstance(saved, newWidgetDraft(fromSurface, saved.widget_type_key));
    const loaded = instanceId
      ? original
      : { ...original, title: `Copy of ${original.title}`, visibleDefault: false };
    setHydratedId(sourceId);
    setDraft(loaded);
    setBaseline(loaded);
  }
  const dirty = canConfigure && !sameDraft(draft, baseline);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'This widget has edits that have not been saved.',
  });
  const presets = useWidgetPresets({
    draft,
    onPick: (preset: WidgetPreset) => {
      setDraft((current) => draftFromPreset(preset.payload, current));
      setPreviewResult(null);
      setPreviewError(null);
      toast.push(`Filled in from “${preset.title}”. Nothing is saved yet.`, 'success', {
        label: 'Undo',
        onClick: () => setDraft(draft),
      });
    },
  });
  const setField =
    <K extends keyof WidgetDraft>(key: K) =>
    (value: WidgetDraft[K]) =>
      setDraft((current) => ({ ...current, [key]: value }));

  const widgetTypes = typesRes.data?.length ? typesRes.data : WIDGET_TYPES_FALLBACK;
  const typeChoices = useMemo(
    () => widgetTypes.map((wt) => ({ value: wt.type, label: wt.title })),
    [widgetTypes],
  );
  const typeTitle =
    typeChoices.find((choice) => choice.value === widgetType)?.label ?? humanize(widgetType);
  const records =
    WIDGET_ENTITY_OPTIONS.find((option) => option.value === spec.entity)?.label ??
    startCase(entityNoun(spec.entity));
  const isNav = isNavigationWidgetType(widgetType);
  const config = useMemo(() => buildWidgetConfig(widgetType, spec), [widgetType, spec]);
  const previewKey = JSON.stringify([tenantId, companyId, widgetType, config, spec.period]);
  useEffect(() => {
    previewRequest.current++;
    setPreviewResult(null);
    setPreviewError(null);
    setPreviewing(false);
  }, [previewKey]);
  const limitUnset = !isNav && isLimitUnset(spec);
  const setSpecField = <K extends keyof WidgetSpec>(key: K, value: WidgetSpec[K]) =>
    setDraft((current) => ({
      ...current,
      spec:
        key === 'entity'
          ? withEntity(current.spec, String(value), entityFieldsIn(modules, String(value)))
          : { ...current.spec, [key]: value },
    }));
  const hydrating = Boolean(tenantId) && sourceId !== undefined && hydratedId !== sourceId;
  const editMissing = hydrating && !poolRes.loading && poolRes.data !== undefined && !saved;

  const handlePreview = async () => {
    if (!tenantId || previewing) return;
    if (limitUnset) return setLimitAsked((times) => times + 1);
    // The answer only shows in the preview, so bring it back if it was hidden.
    setPreviewOpen(true);
    setPreviewing(true);
    const request = ++previewRequest.current;
    setPreviewError(null);
    try {
      const data = await queryRemoteWidgetData({
        tenant_id: tenantId,
        ...(companyId ? { company_id: companyId } : {}),
        widget_type_key: widgetType,
        config,
        period: spec.period,
      });
      if (request !== previewRequest.current) return;
      setPreviewResult(data);
      announce('The preview is ready.');
    } catch (err) {
      if (request === previewRequest.current)
        setPreviewError(err instanceof Error ? err.message : 'The server did not answer.');
    } finally {
      if (request === previewRequest.current) setPreviewing(false);
    }
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!canConfigure || !tenantId || busy) return;
    if (limitUnset) return setLimitAsked((times) => times + 1);
    const cleanTitle = title.trim() || suggestedTitle;
    setBusy(true);
    setSaveError(null);
    try {
      await saveRemoteWidgetInstance({
        tenant_id: tenantId,
        ...(companyId ? { company_id: companyId } : {}),
        ...(instanceId ? { id: instanceId } : {}),
        dashboard_key: dashboardKey,
        widget_type_key: widgetType,
        title: cleanTitle,
        config,
        default_size: defaultSize,
        is_visible_default: visibleDefault,
        drill_down: { page: drillDownPage },
      });
      invalidateErpResources('dashboard:');
      setBaseline(draft);
      toast.push(`Widget "${cleanTitle}" saved`, 'success');
      void navigate(designerPath(dashboardKey));
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : 'Could not save the widget. Try again.');
    } finally {
      setBusy(false);
    }
  };

  const suggestedTitle = `${records}: ${typeTitle}`;
  const backPath = designerPath(fromSurface);
  let editState: ReactNode = null;
  if (hydrating && poolRes.error) {
    editState = (
      <LoadFailed
        title="Could not load this widget"
        error={poolRes.error}
        onRetry={poolRes.reload}
        bare
      />
    );
  } else if (editMissing) {
    editState = (
      <EmptyState
        icon={<SearchXIcon />}
        title="Widget not found"
        hint="It may have been removed, or it belongs to another dashboard. Open it again from the designer."
        action={
          <ButtonLink to={backPath} variant="primary">
            Back to designer
          </ButtonLink>
        }
      />
    );
  } else if (hydrating) {
    editState = (
      <div role="status" aria-label="Loading the widget">
        <SkeletonText lines={8} />
      </div>
    );
  }

  return (
    <ErpPage
      size="default"
      icon={Wand2Icon}
      eyebrow="Dashboard"
      title={instanceId ? 'Edit widget' : sourceId ? 'Duplicate widget' : 'Widget builder'}
      description="Build a figure, chart, list or set of links for a dashboard from your own records."
      actions={
        <ButtonLink
          to={backPath}
          icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
          onClick={(event) => {
            const newTab =
              event.button !== 0 ||
              event.metaKey ||
              event.ctrlKey ||
              event.shiftKey ||
              event.altKey;
            if (!dirty || newTab) return;
            event.preventDefault();
            guard(() => void navigate(backPath));
          }}
        >
          Back to designer
        </ButtonLink>
      }
    >
      <SplitView
        inspectorTitle="Live preview"
        open={previewOpen}
        onOpenChange={setPreviewOpen}
        width="28rem"
        inspectorResetKeys={[previewResult]}
        inspector={
          <PreviewInspector
            config={config}
            result={previewResult}
            error={previewError}
            onRetry={() => void handlePreview()}
          />
        }
      >
        <ErpSection
          title="Widget settings"
          collapsible={false}
          padded
          landmark
          resetKeys={[sourceId]}
        >
          {editState ?? (
            <ErpStack as="form" onSubmit={(e) => void handleSave(e)}>
              {saveError && <ErpFormError>{saveError}</ErpFormError>}
              {!canConfigure && (
                <ErpFormError quiet>
                  Your role can look at this widget but not save it. Ask an administrator for
                  permission to change settings.
                </ErpFormError>
              )}

              {!instanceId && (
                <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 p-[var(--erp-panel-pad,0.75rem)]">
                  <p className="m-0 min-w-0 flex-1 basis-56 text-[13px] text-ink2">
                    Start from a widget that is already filled in, then change what you like.
                  </p>
                  <Btn
                    type="button"
                    icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
                    aria-haspopup="dialog"
                    onClick={presets.open}
                  >
                    Ready widgets
                  </Btn>
                </div>
              )}

              <ErpGrid min="13rem" fit>
                <SelectField
                  label="Dashboard"
                  value={dashboardKey}
                  onChange={setField('dashboardKey')}
                  options={DASHBOARD_SURFACE_CHOICES}
                />
                <SelectField
                  label="Widget type"
                  value={widgetType}
                  onChange={setField('widgetType')}
                  options={typeChoices}
                />
              </ErpGrid>

              <Field label="Widget title" required>
                <TextInput
                  value={title}
                  onChange={(e) => setField('title')(e.target.value)}
                  placeholder={suggestedTitle}
                  autoComplete="off"
                />
              </Field>
              {!title.trim() && (
                <Btn
                  type="button"
                  size="xs"
                  variant="quiet"
                  className="self-start"
                  onClick={() => setField('title')(suggestedTitle)}
                >
                  Use suggested title
                </Btn>
              )}

              {isNav ? (
                <SelectField
                  label="Destination page"
                  value={spec.navPageKey}
                  onChange={(value) => setSpecField('navPageKey', value)}
                  options={PAGE_CHOICES}
                />
              ) : (
                <div ref={source}>
                  <WidgetSourceFields
                    widgetType={widgetType}
                    spec={spec}
                    limitError={
                      limitAsked > 0 && limitUnset
                        ? 'Choose which one, or set the limit back to every record.'
                        : undefined
                    }
                    onChange={setSpecField}
                  />
                </div>
              )}

              <ErpGrid min="11rem" fit align="start">
                <SelectField
                  label="Size"
                  value={defaultSize}
                  onChange={setField('defaultSize')}
                  options={WIDGET_SIZE_CHOICES}
                />
                <SelectField
                  label="Opens this page"
                  value={drillDownPage}
                  onChange={setField('drillDownPage')}
                  options={PAGE_CHOICES}
                />
                <ErpSwitch
                  label="Show by default"
                  hint="Off keeps it in the catalog for people to add."
                  checked={visibleDefault}
                  onChange={setField('visibleDefault')}
                  className="self-end"
                />
              </ErpGrid>

              <div className="flex flex-wrap items-center justify-end gap-2 border-t border-edge pt-[var(--erp-gap,0.75rem)]">
                <Btn
                  type="button"
                  variant="ghost"
                  className="me-auto"
                  icon={<BookmarkPlusIcon aria-hidden="true" className="size-3.5" />}
                  onClick={presets.saveCurrent}
                >
                  Save as template
                </Btn>
                {dirty && (
                  <Btn
                    type="button"
                    variant="quiet"
                    disabled={busy}
                    onClick={() =>
                      guard(() => {
                        setDraft(baseline);
                        setSaveError(null);
                        setLimitAsked(0);
                      })
                    }
                  >
                    Reset changes
                  </Btn>
                )}
                <Btn
                  type="button"
                  variant="ghost"
                  icon={<PlayIcon className="size-3.5" />}
                  disabled={!tenantId}
                  loading={previewing}
                  onClick={() => void handlePreview()}
                >
                  Preview
                </Btn>
                <Btn
                  type="submit"
                  variant="primary"
                  icon={<SaveIcon className="size-3.5" />}
                  disabled={!canConfigure || !tenantId}
                  loading={busy}
                >
                  Save widget
                </Btn>
              </div>
            </ErpStack>
          )}
        </ErpSection>
      </SplitView>
      {presets.dialogs}
      {prompt}
    </ErpPage>
  );
}
