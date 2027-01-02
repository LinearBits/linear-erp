import { useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { LayoutDashboardIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { LoadFailed as LoadFailedRow } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import {
  assignRemoteDashboardToRole,
  saveRemoteDashboardTemplate,
  type DashboardTemplateRecord,
} from '../lib/dashboardDesigner';
import { SelectField } from './SelectField';

const NEW_TEMPLATE = '__new__';

/** Role names by id; a name several roles share says where each one is defined. */
export function roleLabels(rows: readonly ErpRecord[]): Map<string, string> {
  const names = rows.map((r) => pickRecordLabel(r));
  return new Map(
    rows.map((r, i) => {
      const name = names[i] ?? '';
      const scope = r['company_id']
        ? 'this company'
        : r['tenant_id']
          ? 'every company'
          : 'built-in';
      return [
        String(r.id ?? ''),
        names.filter((n) => n === name).length > 1 ? `${name} (${scope})` : name,
      ];
    }),
  );
}
const HEADING = cn(chromeText.sm, 'm-0 flex items-center gap-1.5 font-semibold text-ink');

/** What the viewer has typed or picked and not saved yet; kept by the page so hiding the panel keeps it. */
interface TemplateDrafts {
  readonly label: string;
  readonly roleId: string;
  readonly templateId: string;
}

export const EMPTY_TEMPLATE_DRAFTS: TemplateDrafts = {
  label: '',
  roleId: '',
  templateId: NEW_TEMPLATE,
};

/**
 * The designer's side panel: the surface's saved templates (and saving a new
 * one), and assigning a default dashboard to a role.
 */
export function TemplatesInspector({
  tenantId,
  companyId,
  dashboardKey,
  canConfigure,
  templates,
  error,
  onRetry,
  drafts,
  onDraftsChange,
  currentLayout,
  onApplyTemplate,
}: {
  readonly tenantId: string;
  readonly companyId: string | undefined;
  readonly dashboardKey: string;
  readonly canConfigure: boolean;
  /** Undefined until they load. */
  readonly templates: readonly DashboardTemplateRecord[] | undefined;
  /** Why the saved templates could not be read. */
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly drafts: TemplateDrafts;
  readonly onDraftsChange: (change: (drafts: TemplateDrafts) => TemplateDrafts) => void;
  /** Current layout snapshot persisted alongside saved/role templates. */
  readonly currentLayout?: Readonly<Record<string, unknown>> | undefined;
  /** Restores a template's saved layout onto the surface. */
  readonly onApplyTemplate?:
    | ((template: DashboardTemplateRecord) => Promise<void> | void)
    | undefined;
}) {
  const toast = useToast();
  const templatesId = useId();
  const assignId = useId();
  const company = companyId ? { company_id: companyId } : {};
  const { label: templateLabel, roleId, templateId: assignTemplateId } = drafts;
  const setDraft =
    <K extends keyof TemplateDrafts>(key: K) =>
    (value: TemplateDrafts[K]) =>
      onDraftsChange((current) => ({ ...current, [key]: value }));
  const [busy, setBusy] = useState<'save-template' | 'assign-role' | `apply:${string}` | null>(
    null,
  );
  const labelRef = useRef<HTMLInputElement>(null);

  const roles = useErpResource(
    tenantId && canConfigure ? `entity:Role:dashboard-designer:${tenantId}` : null,
    (signal) => listEntities('Role', { size: 100, sort: 'name', signal }),
  );
  const roleRows = useMemo<readonly ErpRecord[]>(() => roles.data?.items ?? [], [roles.data]);
  const roleNames = useMemo(() => roleLabels(roleRows), [roleRows]);
  const roleChoices = useMemo(
    () => [
      { value: '', label: 'Select role…' },
      ...roleRows.map((r) => ({ value: String(r.id), label: roleNames.get(String(r.id)) ?? '' })),
    ],
    [roleRows, roleNames],
  );
  const templateChoices = [
    { value: NEW_TEMPLATE, label: 'Create role-specific template' },
    ...(templates ?? [])
      .filter((t) => (t.company_id ?? '') === (companyId ?? ''))
      .map((t) => ({ value: t.id, label: t.label })),
  ];

  const handleSaveTemplate = async (event: FormEvent) => {
    event.preventDefault();
    const label = templateLabel.trim();
    if (!label || !canConfigure || busy !== null) return;
    setBusy('save-template');
    try {
      await saveRemoteDashboardTemplate({
        tenant_id: tenantId,
        ...company,
        dashboard_key: dashboardKey,
        label,
        scope: companyId ? 'company' : 'tenant',
        is_default: true,
        ...(currentLayout ? { layout: currentLayout } : {}),
      });
      setDraft('label')('');
      toast.push(`Template "${label}" saved`, 'success');
      invalidateErpResources('dashboard:designer:templates:');
      labelRef.current?.focus();
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not save the template. Try again.',
        'error',
      );
    } finally {
      setBusy(null);
    }
  };

  const handleAssignRole = async () => {
    if (!roleId || !canConfigure || busy !== null) return;
    setBusy('assign-role');
    try {
      const chosenTemplate =
        assignTemplateId !== NEW_TEMPLATE
          ? templates?.find((t) => t.id === assignTemplateId)
          : undefined;
      await assignRemoteDashboardToRole({
        tenant_id: tenantId,
        ...company,
        dashboard_key: dashboardKey,
        role_id: roleId,
        ...(chosenTemplate
          ? {
              template_id: chosenTemplate.id,
              label: chosenTemplate.label,
              ...(chosenTemplate.layout ? { layout: chosenTemplate.layout } : {}),
            }
          : currentLayout
            ? { layout: currentLayout }
            : {}),
        is_default: true,
      });
      toast.push('Default dashboard assigned to role', 'success');
      invalidateErpResources('dashboard:designer:templates:');
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not assign the dashboard. Try again.',
        'error',
      );
    } finally {
      setBusy(null);
    }
  };

  const handleApply = async (tpl: DashboardTemplateRecord) => {
    if (!onApplyTemplate || busy !== null) return;
    setBusy(`apply:${tpl.id}`);
    try {
      await onApplyTemplate(tpl);
      toast.push(`Applied "${tpl.label}" layout`, 'success');
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not apply the template layout.',
        'error',
      );
    } finally {
      setBusy(null);
    }
  };

  return (
    <ErpStack className="p-[var(--erp-panel-pad,0.75rem)]">
      <ErpStack as="section" tight aria-labelledby={templatesId}>
        <h3 id={templatesId} className={HEADING}>
          Saved templates
          {templates && (
            <span className="erp-section__count rounded-full px-1.5 text-[12px] leading-4 font-medium tabular-nums">
              {formatCount(templates.length)}
            </span>
          )}
        </h3>
        {error ? (
          <LoadFailed title="Could not load the templates" error={error} onRetry={onRetry} bare />
        ) : !templates ? (
          <Skeleton className="h-16 w-full" ariaLabel="Loading the templates" />
        ) : templates.length === 0 ? (
          <EmptyState
            className="py-4"
            icon={<LayoutDashboardIcon />}
            title="No templates saved yet"
            hint="Name one below, then give it to a role."
          />
        ) : (
          <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge">
            {templates.map((tpl) => {
              const roleName = roleNames.get(tpl.role_id ?? '') ?? '';
              const hasLayout = Boolean(tpl.layout && Object.keys(tpl.layout).length > 0);
              return (
                <li
                  key={tpl.id}
                  className={cn(chromeText.sm, 'flex items-center justify-between gap-2 px-3 py-2')}
                >
                  <div className="min-w-0">
                    <p className="truncate font-medium text-ink">{tpl.label}</p>
                    <p className={cn(chromeText.xs, 'text-ink3')}>
                      {tpl.company_id ? 'This company only' : 'Every company'}
                      {roleName ? ` · Role: ${roleName}` : ''}
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5">
                    {tpl.is_default && (
                      <Chip tone="good" icon={null}>
                        Default
                      </Chip>
                    )}
                    {onApplyTemplate && hasLayout && (
                      <Btn
                        size="xs"
                        variant="ghost"
                        disabled={busy !== null}
                        loading={busy === `apply:${tpl.id}`}
                        onClick={() => void handleApply(tpl)}
                      >
                        Apply
                      </Btn>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
        {canConfigure && (
          <form
            className="flex flex-wrap items-center gap-2"
            onSubmit={(event) => void handleSaveTemplate(event)}
          >
            <TextInput
              ref={labelRef}
              value={templateLabel}
              onChange={(e) => setDraft('label')(e.target.value)}
              placeholder="New template label"
              aria-label="New template label"
              autoComplete="off"
              className="h-8 min-w-0 flex-1"
            />
            <Btn
              type="submit"
              size="sm"
              variant="primary"
              disabled={busy !== null || !templateLabel.trim()}
              loading={busy === 'save-template'}
            >
              Save template
            </Btn>
          </form>
        )}
      </ErpStack>

      <ErpStack
        as="section"
        tight
        aria-labelledby={assignId}
        className="border-t border-edge pt-[var(--erp-section-gap,0.75rem)]"
      >
        <h3 id={assignId} className={HEADING}>
          Assign default dashboard to role
        </h3>
        {!canConfigure ? (
          <p className={cn(chromeText.sm, 'text-ink3')}>
            Your role cannot set defaults for other roles. Ask a workspace admin.
          </p>
        ) : (
          <>
            {roles.lastError ? (
              <LoadFailedRow
                quiet
                what="the roles"
                error={roles.lastError}
                onRetry={roles.reload}
              />
            ) : (
              <SelectField
                label="Target role"
                value={roleId}
                onChange={setDraft('roleId')}
                options={roleChoices}
              />
            )}
            <SelectField
              label="Template (optional)"
              value={assignTemplateId}
              onChange={setDraft('templateId')}
              options={templateChoices}
            />
            <Btn
              size="sm"
              variant="primary"
              className="self-start"
              disabled={busy !== null || !roleId}
              loading={busy === 'assign-role'}
              onClick={() => void handleAssignRole()}
            >
              Assign as role default
            </Btn>
          </>
        )}
      </ErpStack>
    </ErpStack>
  );
}
