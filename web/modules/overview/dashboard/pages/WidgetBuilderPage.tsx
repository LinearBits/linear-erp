import { useMemo, useState, type FormEvent, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowLeftIcon, PlayIcon, SaveIcon, SearchXIcon, Wand2Icon } from 'lucide-react';
import {
  announce,
  Btn,
  EmptyState,
  Field,
  SkeletonText,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompanyId, useErpSession } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import {
  DASHBOARD_SURFACE_CHOICES,
  designerPath,
  WIDGET_PAGE_OPTIONS,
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
  newWidgetDraft,
  sameDraft,
  withEntity,
  type WidgetDraft,
  type WidgetSpec,
} from '../lib/widgetSpec';
import { JsonBlock } from '../components/JsonBlock';
import { SelectField, type SelectChoice } from '../components/SelectField';
import { WidgetSourceFields } from '../components/WidgetSourceFields';

const PAGE_CHOICES: readonly SelectChoice[] = WIDGET_PAGE_OPTIONS.map((page) => ({
  value: page.key,
  label: page.label,
}));

const PREVIEW_PREF = 'inspector';

const SIZE_CHOICES: readonly SelectChoice[] = [
  { value: 'sm', label: 'Compact (1 col)' },
  { value: 'md', label: 'Medium (2 cols)' },
  { value: 'lg', label: 'Wide (3 cols)' },
  { value: 'full', label: 'Full row' },
];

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
      {error && <LoadFailed title="The test query failed" error={error} onRetry={onRetry} bare />}
      <JsonBlock label="Generated config JSON" className="max-h-52">
        {JSON.stringify(config, null, 2)}
      </JsonBlock>
      <JsonBlock label="Live query response">
        {result === null
          ? 'Click "Test query" to evaluate this widget against live workspace data.'
          : JSON.stringify(result, null, 2)}
      </JsonBlock>
    </ErpStack>
  );
}

export default function WidgetBuilderPage() {
  const [instanceParam] = useQueryParam('instance', '');
  const [surfaceParam] = useQueryParam('dashboard', '');
  const [typeParam] = useQueryParam('type', '');
  const navigate = useNavigate();
  const session = useErpSession();
  const can = useErpCan();
  const toast = useToast();
  const canConfigure = can('settings:configure');
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const companyId = useErpCompanyId();

  const instanceId = instanceParam.trim() || undefined;
  const fromSurface = surfaceParam.trim() || 'main';
  const [draft, setDraft] = useState<WidgetDraft>(() =>
    newWidgetDraft(fromSurface, typeParam.trim() || 'kpi-metric'),
  );
  const [baseline, setBaseline] = useState(draft);
  const [hydratedId, setHydratedId] = useState<string | null>(null);
  const { dashboardKey, widgetType, title, spec, drillDownPage, defaultSize, visibleDefault } =
    draft;

  const [busy, setBusy] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [previewResult, setPreviewResult] = useState<unknown>(null);
  const [previewError, setPreviewError] = useState<string | null>(null);
  const [previewing, setPreviewing] = useState(false);
  const [previewOpen, setPreviewOpen] = useScreenPref<boolean>(PREVIEW_PREF, true);

  const moduleCode = moduleCodeForSurface(dashboardKey);
  const typesRes = useErpResource(
    tenantId ? `dashboard:builder:types:${tenantId}:${moduleCode ?? 'all'}` : null,
    (signal) => listRemoteWidgetTypes(tenantId, moduleCode, signal),
  );
  const poolRes = useErpResource(
    tenantId && instanceId
      ? `dashboard:builder:pool:${tenantId}:${companyId ?? ''}:${dashboardKey}`
      : null,
    (signal) => listRemoteWidgetInstances(tenantId, companyId, dashboardKey, signal),
  );

  const saved =
    instanceId && hydratedId !== instanceId
      ? poolRes.data?.find((item) => item.id === instanceId)
      : undefined;
  if (instanceId && saved) {
    const loaded = draftFromInstance(saved, draft);
    setHydratedId(instanceId);
    setDraft(loaded);
    setBaseline(loaded);
  }
  const dirty = canConfigure && !sameDraft(draft, baseline);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'This widget has edits that have not been saved.',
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
  const isNav = isNavigationWidgetType(widgetType);
  const config = useMemo(() => buildWidgetConfig(widgetType, spec), [widgetType, spec]);
  const setSpecField = <K extends keyof WidgetSpec>(key: K, value: WidgetSpec[K]) =>
    setDraft((current) => ({
      ...current,
      spec:
        key === 'entity'
          ? withEntity(current.spec, String(value))
          : { ...current.spec, [key]: value },
    }));
  const hydrating = Boolean(tenantId) && instanceId !== undefined && hydratedId !== instanceId;
  const editMissing =
    hydrating &&
    !poolRes.loading &&
    poolRes.data !== undefined &&
    !poolRes.data.some((w) => w.id === instanceId);

  const handlePreview = async () => {
    if (!tenantId) return;
    // The answer only shows in the preview, so bring it back if it was hidden.
    setPreviewOpen(true);
    setPreviewing(true);
    setPreviewError(null);
    try {
      const data = await queryRemoteWidgetData({
        tenant_id: tenantId,
        ...(companyId ? { company_id: companyId } : {}),
        widget_type_key: widgetType,
        config,
        period: spec.period,
      });
      setPreviewResult(data);
      announce('The test query answered. Its response is in the live preview.');
    } catch (err) {
      setPreviewError(err instanceof Error ? err.message : 'Preview failed');
    } finally {
      setPreviewing(false);
    }
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!canConfigure || !tenantId || busy) return;
    const cleanTitle = title.trim() || `${spec.entity} ${widgetType}`;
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
      setSaveError(err instanceof Error ? err.message : 'Could not save widget');
    } finally {
      setBusy(false);
    }
  };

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
        hint="It may have been removed, or it belongs to another surface. Open it again from the designer."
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
      title={instanceId ? 'Edit widget' : 'Widget builder'}
      description="Author custom KPI metrics, charts, alert lists, and quick-navigation widgets backed by live ERP queries."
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
          title="Widget specification"
          collapsible={false}
          padded
          landmark
          resetKeys={[instanceId]}
        >
          {editState ?? (
            <ErpStack as="form" onSubmit={(e) => void handleSave(e)}>
              {saveError && <ErpFormError>{saveError}</ErpFormError>}
              {!canConfigure && (
                <ErpFormError quiet>
                  Requires <code className="font-mono">settings:configure</code> permission to save
                  widgets.
                </ErpFormError>
              )}

              <ErpGrid min="13rem" fit>
                <SelectField
                  label="Target dashboard surface"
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
                  placeholder={`${spec.entity} summary`}
                  autoComplete="off"
                />
              </Field>

              {isNav ? (
                <SelectField
                  label="Destination page"
                  value={spec.navPageKey}
                  onChange={(value) => setSpecField('navPageKey', value)}
                  options={PAGE_CHOICES}
                />
              ) : (
                <WidgetSourceFields widgetType={widgetType} spec={spec} onChange={setSpecField} />
              )}

              <ErpGrid min="11rem" fit align="start">
                <SelectField
                  label="Grid size"
                  value={defaultSize}
                  onChange={setField('defaultSize')}
                  options={SIZE_CHOICES}
                />
                <SelectField
                  label="Drill-down target"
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
                  icon={<PlayIcon className="size-3.5" />}
                  disabled={!tenantId}
                  loading={previewing}
                  onClick={() => void handlePreview()}
                >
                  Test query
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
      {prompt}
    </ErpPage>
  );
}
