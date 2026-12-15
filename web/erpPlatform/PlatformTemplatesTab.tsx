import { useState, type FormEvent } from 'react';
import { Pencil, Plus, Sparkles, Trash2, Workflow } from 'lucide-react';
import {
  Btn,
  Chip,
  EmptyState,
  Field,
  Notice,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  deletePlatformLogicTemplate,
  deletePlatformWorkflowTemplate,
  fetchPlatformLogicTemplates,
  fetchPlatformSystemSettings,
  fetchPlatformWorkflowTemplates,
  savePlatformLogicTemplate,
  savePlatformSystemSetting,
  savePlatformWorkflowTemplate,
} from './api/platformApi';
import { invalidateErpResources, useErpResource } from './api/useErpResource';
import { manageControl, useErpPlatformCanManage } from './access';
import { ErpPanel } from './ui';
import { Segments } from './ui';
import { Sheet } from '@linearbits/sdk/ui';

type SubTab = 'workflow' | 'logic' | 'settings';

export function PlatformTemplatesTab() {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const [sub, setSub] = useState<SubTab>('workflow');
  const [editing, setEditing] = useState<{
    kind: SubTab;
    id?: string;
    name: string;
    keyOrCode: string;
    description: string;
    payload: string;
  } | null>(null);
  const [saving, setSaving] = useState(false);

  const workflowTemplates = useErpResource(
    sub === 'workflow' ? 'platform:wf-templates' : null,
    fetchPlatformWorkflowTemplates,
    { unscoped: true },
  );
  const logicTemplates = useErpResource(
    sub === 'logic' ? 'platform:logic-templates' : null,
    fetchPlatformLogicTemplates,
    { unscoped: true },
  );
  const systemSettings = useErpResource(
    sub === 'settings' ? 'platform:system-settings' : null,
    fetchPlatformSystemSettings,
    { unscoped: true },
  );

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!editing) return;
    setSaving(true);
    try {
      let parsed: Record<string, unknown> = {};
      if (editing.payload.trim()) {
        parsed = JSON.parse(editing.payload) as Record<string, unknown>;
      }
      if (editing.kind === 'workflow') {
        await savePlatformWorkflowTemplate(
          {
            ...parsed,
            name: editing.name.trim(),
            description: editing.description.trim(),
          },
          editing.id,
        );
        invalidateErpResources('platform:wf-templates');
      } else if (editing.kind === 'logic') {
        await savePlatformLogicTemplate(
          {
            ...parsed,
            name: editing.name.trim(),
            logic_key: editing.keyOrCode.trim() || parsed['logic_key'],
            description: editing.description.trim(),
          },
          editing.id,
        );
        invalidateErpResources('platform:logic-templates');
      } else {
        await savePlatformSystemSetting(
          {
            ...parsed,
            setting_key: editing.keyOrCode.trim() || parsed['setting_key'],
            description: editing.description.trim(),
          },
          editing.id,
        );
        invalidateErpResources('platform:system-settings');
      }
      toast.push('Saved', 'success');
      setEditing(null);
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Save failed', 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Segments
          value={sub}
          onChange={setSub}
          options={[
            { value: 'workflow', label: 'Workflow Templates' },
            { value: 'logic', label: 'Logic Defaults' },
            { value: 'settings', label: 'System Settings' },
          ]}
          label="Platform registries"
        />
        <Btn
          size="sm"
          variant="primary"
          icon={<Plus className="size-3.5" />}
          {...manageControl(canManage)}
          onClick={() =>
            setEditing({
              kind: sub,
              name: '',
              keyOrCode: '',
              description: '',
              payload: '{}',
            })
          }
        >
          New entry
        </Btn>
      </div>

      {sub === 'workflow' && (
        <ErpPanel title="Platform Workflow Templates">
          {workflowTemplates.error && (
            <Notice
              className="m-3"
              badge="Error"
              badgeTone="warning"
              title="Failed to load workflow templates"
              description={workflowTemplates.error}
            />
          )}
          {workflowTemplates.loading && !workflowTemplates.data ? (
            <div className="p-4">
              <Skeleton className="h-10 w-full" />
            </div>
          ) : (workflowTemplates.data ?? []).length === 0 ? (
            <EmptyState icon={<Workflow />} title="No platform workflow templates" />
          ) : (
            <ul className="divide-y divide-edge">
              {(workflowTemplates.data ?? []).map((item) => {
                const id = String(item['id'] ?? '');
                const name = String(item['name'] ?? item['title'] ?? id);
                return (
                  <li
                    key={id}
                    className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="font-medium text-ink">{name}</div>
                      <div className="text-xs text-ink3">
                        {String(item['description'] ?? item['category'] ?? id)}
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <Chip tone={item['is_active'] === false ? 'muted' : 'good'}>
                        {item['is_active'] === false ? 'Draft' : 'Published'}
                      </Chip>
                      <Btn
                        size="xs"
                        variant="ghost"
                        icon={<Pencil className="size-3" />}
                        onClick={() =>
                          setEditing({
                            kind: 'workflow',
                            id,
                            name: String(item['name'] ?? ''),
                            keyOrCode: '',
                            description: String(item['description'] ?? ''),
                            payload: JSON.stringify(item, null, 2),
                          })
                        }
                      >
                        {canManage ? 'Edit' : 'View'}
                      </Btn>
                      <Btn
                        size="xs"
                        variant="ghost"
                        icon={<Trash2 className="size-3" />}
                        {...manageControl(canManage)}
                        onClick={() =>
                          void (async () => {
                            try {
                              await deletePlatformWorkflowTemplate(id);
                              toast.push('Deleted workflow template', 'success');
                              invalidateErpResources('platform:wf-templates');
                            } catch (err) {
                              toast.push(
                                err instanceof Error ? err.message : 'Delete failed',
                                'error',
                              );
                            }
                          })()
                        }
                      >
                        Delete
                      </Btn>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </ErpPanel>
      )}

      {sub === 'logic' && (
        <ErpPanel title="Platform Logic Engine Templates">
          {logicTemplates.error && (
            <Notice
              className="m-3"
              badge="Error"
              badgeTone="warning"
              title="Failed to load logic templates"
              description={logicTemplates.error}
            />
          )}
          {(logicTemplates.data ?? []).length === 0 && !logicTemplates.loading ? (
            <EmptyState icon={<Sparkles />} title="No platform logic templates" />
          ) : (
            <ul className="divide-y divide-edge">
              {(logicTemplates.data ?? []).map((item) => {
                const id = String(item['id'] ?? '');
                return (
                  <li
                    key={id}
                    className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="font-medium text-ink">
                        {String(item['name'] ?? item['logic_key'] ?? id)}
                      </div>
                      <div className="font-mono text-xs text-ink3">
                        {String(item['logic_key'] ?? '')}
                      </div>
                    </div>
                    <div className="flex items-center gap-1">
                      <Btn
                        size="xs"
                        variant="ghost"
                        icon={<Pencil className="size-3" />}
                        onClick={() =>
                          setEditing({
                            kind: 'logic',
                            id,
                            name: String(item['name'] ?? ''),
                            keyOrCode: String(item['logic_key'] ?? ''),
                            description: String(item['description'] ?? ''),
                            payload: JSON.stringify(item, null, 2),
                          })
                        }
                      >
                        {canManage ? 'Edit' : 'View'}
                      </Btn>
                      <Btn
                        size="xs"
                        variant="ghost"
                        icon={<Trash2 className="size-3" />}
                        {...manageControl(canManage)}
                        onClick={() =>
                          void (async () => {
                            try {
                              await deletePlatformLogicTemplate(id);
                              toast.push('Deleted logic template', 'success');
                              invalidateErpResources('platform:logic-templates');
                            } catch (err) {
                              toast.push(
                                err instanceof Error ? err.message : 'Delete failed',
                                'error',
                              );
                            }
                          })()
                        }
                      >
                        Delete
                      </Btn>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </ErpPanel>
      )}

      {sub === 'settings' && (
        <ErpPanel title="Platform System Settings">
          {systemSettings.error && (
            <Notice
              className="m-3"
              badge="Error"
              badgeTone="warning"
              title="Failed to load system settings"
              description={systemSettings.error}
            />
          )}
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                <tr>
                  <th className="px-3 py-2">Category</th>
                  <th className="px-3 py-2">Key</th>
                  <th className="px-3 py-2">Value</th>
                  <th className="px-3 py-2 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {(systemSettings.data ?? []).map((row) => {
                  const id = String(row['id']);
                  return (
                    <tr key={id} className="hover:bg-panel2/60">
                      <td className="px-3 py-2 text-ink3">{String(row['category'] ?? '—')}</td>
                      <td className="px-3 py-2 font-mono text-ink">
                        {String(row['setting_key'] ?? '—')}
                      </td>
                      <td className="px-3 py-2 font-mono text-ink2">
                        {JSON.stringify(row['setting_value'] ?? '')}
                      </td>
                      <td className="px-3 py-2 text-right">
                        <Btn
                          size="xs"
                          variant="ghost"
                          icon={<Pencil className="size-3" />}
                          onClick={() =>
                            setEditing({
                              kind: 'settings',
                              id,
                              name: '',
                              keyOrCode: String(row['setting_key'] ?? ''),
                              description: String(row['description'] ?? ''),
                              payload: JSON.stringify(
                                {
                                  category: row['category'] ?? 'general',
                                  setting_value: row['setting_value'] ?? '',
                                },
                                null,
                                2,
                              ),
                            })
                          }
                        >
                          {canManage ? 'Edit' : 'View'}
                        </Btn>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </ErpPanel>
      )}

      <Sheet
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={`${editing?.id ? 'Edit' : 'New'} ${editing?.kind ?? ''} entry`}
      >
        {editing && (
          <form onSubmit={(e) => void handleSave(e)} className="space-y-3">
            <fieldset disabled={!canManage} className="m-0 min-w-0 space-y-3 border-0 p-0">
              {editing.kind !== 'settings' && (
                <Field label="Name" dense>
                  <TextInput
                    value={editing.name}
                    onChange={(e) => setEditing({ ...editing, name: e.target.value })}
                    required
                  />
                </Field>
              )}
              {editing.kind !== 'workflow' && (
                <Field label={editing.kind === 'logic' ? 'Logic Key' : 'Setting Key'} dense>
                  <TextInput
                    value={editing.keyOrCode}
                    onChange={(e) => setEditing({ ...editing, keyOrCode: e.target.value })}
                    required
                  />
                </Field>
              )}
              <Field label="Description" dense>
                <TextInput
                  value={editing.description}
                  onChange={(e) => setEditing({ ...editing, description: e.target.value })}
                />
              </Field>
              <Field label="JSON Payload" dense>
                <TextArea
                  rows={6}
                  className="font-mono text-xs"
                  value={editing.payload}
                  onChange={(e) => setEditing({ ...editing, payload: e.target.value })}
                />
              </Field>
            </fieldset>
            <div className="flex justify-end gap-2">
              <Btn type="button" variant="ghost" onClick={() => setEditing(null)}>
                Cancel
              </Btn>
              <Btn type="submit" variant="primary" {...manageControl(canManage, saving)}>
                {saving ? 'Saving…' : 'Save'}
              </Btn>
            </div>
          </form>
        )}
      </Sheet>
    </div>
  );
}
