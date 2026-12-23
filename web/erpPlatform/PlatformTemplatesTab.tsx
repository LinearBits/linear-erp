import { useEffect, useId, useMemo, useState, type FormEvent } from 'react';
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, Chip, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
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
import { invalidateErpResources } from './api/useErpResource';
import { manageControl, useErpPlatformCanManage } from './access';
import { usePlatformRead } from './usePlatformRead';
import { PlatformCollection } from './PlatformCollection';
import { Segments } from './ui';
import { Sheet } from '@linearbits/sdk/ui';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';

type SubTab = 'workflow' | 'logic' | 'settings';

interface RegistryDraft {
  kind: SubTab;
  id?: string;
  name: string;
  keyOrCode: string;
  description: string;
  payload: string;
}

function parsePayload(text: string): Record<string, unknown> | null {
  try {
    const parsed: unknown = JSON.parse(text.trim() || '{}');
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

export function PlatformTemplatesTab({
  onDraftGuard,
}: {
  readonly onDraftGuard?: RegisterPlatformDraft | undefined;
}) {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const [sub, setSub] = useState<SubTab>('workflow');
  const [draft, setEditing] = useState<RegistryDraft | null>(null);
  const [original, setOriginal] = useState<RegistryDraft | null>(null);
  const [saving, setSaving] = useState(false);
  const openEditor = (entry: RegistryDraft) => {
    setOriginal(entry);
    setEditing(entry);
  };

  const workflowTemplates = usePlatformRead(
    sub === 'workflow' ? 'platform:wf-templates' : null,
    fetchPlatformWorkflowTemplates,
  );
  const logicTemplates = usePlatformRead(
    sub === 'logic' ? 'platform:logic-templates' : null,
    fetchPlatformLogicTemplates,
  );
  const systemSettings = usePlatformRead(
    sub === 'settings' ? 'platform:system-settings' : null,
    fetchPlatformSystemSettings,
  );

  const read =
    sub === 'workflow' ? workflowTemplates : sub === 'logic' ? logicTemplates : systemSettings;
  const editing =
    draft &&
    draft.kind === sub &&
    (draft.id ? read.data?.some((item) => String(item['id']) === draft.id) : canManage)
      ? draft
      : null;
  const dirty = Boolean(
    canManage &&
    editing &&
    original &&
    (editing.name !== original.name ||
      editing.keyOrCode !== original.keyOrCode ||
      editing.description !== original.description ||
      editing.payload !== original.payload),
  );
  const { guard, prompt } = usePlatformDraft(
    dirty,
    onDraftGuard,
    'Closing discards your changes to this configuration record.',
  );
  const closeEditor = () => guard(() => setEditing(null));
  useEffect(() => {
    if (draft && !editing) setEditing(null);
  }, [draft, editing]);
  const issueId = useId();
  const parsed = useMemo(() => parsePayload(editing?.payload || ''), [editing?.payload]);
  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!canManage || !editing || saving || !parsed) return;
    setSaving(true);
    try {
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
          onChange={(next) => {
            if (next !== sub) guard(() => setSub(next));
          }}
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
          icon={<PlusIcon className="size-3.5" />}
          {...manageControl(canManage)}
          onClick={() =>
            openEditor({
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
        <PlatformCollection
          title="Platform Workflow Templates"
          read={workflowTemplates}
          label="workflow templates"
          empty="No platform workflow templates"
          terms={(item) => [
            String(item['name'] ?? ''),
            String(item['title'] ?? ''),
            String(item['description'] ?? ''),
            String(item['category'] ?? ''),
            String(item['id'] ?? ''),
          ]}
          filters={[
            { label: 'Published', matches: (item) => item['is_active'] !== false },
            { label: 'Draft', matches: (item) => item['is_active'] === false },
          ]}
        >
          {(visible) => (
            <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
              {visible.map((item) => {
                const id = String(item['id'] ?? '');
                const name = String(item['name'] ?? item['title'] ?? id);
                return (
                  <li
                    key={id}
                    className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 text-sm"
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
                        icon={<PencilIcon className="size-3" />}
                        onClick={() =>
                          openEditor({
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
                        icon={<Trash2Icon className="size-3" />}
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
        </PlatformCollection>
      )}

      {sub === 'logic' && (
        <PlatformCollection
          title="Platform Logic Engine Templates"
          read={logicTemplates}
          label="logic templates"
          empty="No platform logic templates"
          terms={(item) => [
            String(item['name'] ?? ''),
            String(item['logic_key'] ?? ''),
            String(item['description'] ?? ''),
            String(item['id'] ?? ''),
          ]}
        >
          {(visible) => (
            <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
              {visible.map((item) => {
                const id = String(item['id'] ?? '');
                return (
                  <li
                    key={id}
                    className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 text-sm"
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
                        icon={<PencilIcon className="size-3" />}
                        onClick={() =>
                          openEditor({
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
                        icon={<Trash2Icon className="size-3" />}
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
        </PlatformCollection>
      )}

      {sub === 'settings' && (
        <PlatformCollection
          title="Platform System Settings"
          read={systemSettings}
          label="settings"
          empty="No system settings"
          terms={(item) => [
            String(item['setting_key'] ?? ''),
            String(item['description'] ?? ''),
            String(item['category'] ?? ''),
            String(item['id'] ?? ''),
          ]}
        >
          {(visible) => (
            <div className="overflow-x-auto">
              <table
                aria-label="System settings"
                className="erp-directory erp-directory--settings w-full text-left text-xs"
              >
                <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                  <tr>
                    <th scope="col" className="px-3 py-2">
                      Category
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Key
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Value
                    </th>
                    <th scope="col" className="px-3 py-2 text-right">
                      Actions
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {visible.map((row) => {
                    const id = String(row['id']);
                    return (
                      <tr key={id} className="hover:bg-panel2/60">
                        <td className="px-3 py-2 text-ink3">{String(row['category'] ?? '—')}</td>
                        <td className="px-3 py-2 font-mono text-ink">
                          {String(row['setting_key'] ?? '—')}
                        </td>
                        <td className="px-3 py-2 font-mono text-ink2">
                          <span className="line-clamp-2">
                            {JSON.stringify(row['setting_value'] ?? '')}
                          </span>
                        </td>
                        <td className="px-3 py-2 text-right">
                          <Btn
                            size="xs"
                            variant="ghost"
                            icon={<PencilIcon className="size-3" />}
                            onClick={() =>
                              openEditor({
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
          )}
        </PlatformCollection>
      )}

      <Sheet
        open={editing !== null}
        onClose={closeEditor}
        title={`${editing?.id ? (canManage ? 'Edit' : 'View') : 'New'} ${editing?.kind ?? ''} entry`}
      >
        {editing && (
          <form onSubmit={(e) => void handleSave(e)} className="erp-platform-details space-y-3">
            <fieldset
              disabled={!canManage || saving}
              className="m-0 min-w-0 space-y-3 border-0 p-0"
            >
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
                  rows={8}
                  spellCheck={false}
                  aria-invalid={!parsed}
                  aria-describedby={parsed ? undefined : issueId}
                  className="font-mono text-xs"
                  value={editing.payload}
                  onChange={(e) => setEditing({ ...editing, payload: e.target.value })}
                />
              </Field>
              {!parsed && (
                <p role="alert" id={issueId} className="text-xs text-bad">
                  Enter a valid JSON object with keys in double quotes.
                </p>
              )}
              {canManage && (
                <Btn
                  type="button"
                  size="xs"
                  variant="quiet"
                  disabled={!parsed}
                  onClick={() => {
                    if (parsed)
                      setEditing({ ...editing, payload: JSON.stringify(parsed, null, 2) });
                  }}
                >
                  Format JSON
                </Btn>
              )}
            </fieldset>
            <div className="flex justify-end gap-2">
              <Btn type="button" variant="ghost" onClick={closeEditor}>
                Cancel
              </Btn>
              <Btn type="submit" variant="primary" {...manageControl(canManage, saving || !parsed)}>
                {saving ? 'Saving…' : 'Save'}
              </Btn>
            </div>
          </form>
        )}
      </Sheet>
      {prompt}
    </div>
  );
}
