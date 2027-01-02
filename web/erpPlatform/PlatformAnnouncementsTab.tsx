import { useState, type FormEvent } from 'react';
import { MegaphoneIcon, Trash2Icon } from 'lucide-react';
import { Btn, Chip, cn, Field, INPUT_CLS, TextArea, TextInput } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import type { ConfirmOptions } from '@/lib/chrome/confirmDialogStore';
import {
  deletePlatformAnnouncement,
  fetchPlatformAnnouncements,
  savePlatformAnnouncement,
} from './api/platformApi';
import type { PlatformMutationSpec } from './PlatformDlqTab';
import { PlatformCollection } from './PlatformCollection';
import { usePlatformRead } from './usePlatformRead';
import { ErpPanel } from './ui';

function isValidActionUrl(url: string): boolean {
  if (url === '') return true;
  if (url.startsWith('/')) return !url.startsWith('//');
  try {
    const parsed = new URL(url);
    return parsed.protocol === 'http:' || parsed.protocol === 'https:';
  } catch {
    return false;
  }
}

export function PlatformAnnouncementsTab({
  canManage,
  pendingFor,
  onMutate,
  onConfirmRemoval,
}: {
  readonly canManage: boolean;
  readonly pendingFor: (resource: PlatformMutationSpec['resource'], id: string | null) => boolean;
  readonly onMutate: (spec: PlatformMutationSpec) => Promise<void>;
  readonly onConfirmRemoval: (
    question: ConfirmOptions,
    spec: PlatformMutationSpec,
  ) => Promise<void>;
}) {
  const [title, setTitle] = useState('');
  const [message, setMessage] = useState('');
  const [actionUrl, setActionUrl] = useState('');
  const [urlError, setUrlError] = useState<string | undefined>();
  const [severity, setSeverity] = useState<'info' | 'warning' | 'critical'>('info');
  const announcements = usePlatformRead('platform:announcements', fetchPlatformAnnouncements);
  const publishing = pendingFor('platform:announcements', null);

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    const cleanTitle = title.trim();
    const cleanMsg = message.trim();
    const cleanUrl = actionUrl.trim();
    if (!cleanTitle || !cleanMsg) return;
    if (!isValidActionUrl(cleanUrl)) {
      setUrlError('Enter an https:// URL or a path starting with /');
      return;
    }
    setUrlError(undefined);
    await onMutate({
      resource: 'platform:announcements',
      id: null,
      execute: async () => {
        await savePlatformAnnouncement({
          title: cleanTitle,
          message: cleanMsg,
          severity,
          ...(cleanUrl ? { action_url: cleanUrl } : {}),
        });
        setTitle('');
        setMessage('');
        setActionUrl('');
      },
      success: 'Announcement published',
      failure: 'Could not save announcement',
    });
  };

  return (
    <div className="erp-platform-announcements grid gap-4">
      <ErpPanel title="Publish announcement">
        <form onSubmit={(e) => void handleSave(e)} className="flex flex-col gap-3 p-4">
          <Field label="Title" dense>
            <TextInput
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              disabled={!canManage || publishing}
              required
            />
          </Field>
          <Field label="Severity" dense>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={severity}
              disabled={!canManage || publishing}
              onChange={(e) => setSeverity(e.target.value as 'info' | 'warning' | 'critical')}
            >
              <option value="info">Info</option>
              <option value="warning">Warning</option>
              <option value="critical">Critical</option>
            </select>
          </Field>
          <Field label="Message" dense>
            <TextArea
              rows={3}
              value={message}
              onChange={(e) => setMessage(e.target.value)}
              disabled={!canManage || publishing}
              required
            />
          </Field>
          <Field label="Action URL (optional)" error={urlError} dense>
            <TextInput
              type="text"
              inputMode="url"
              value={actionUrl}
              onChange={(e) => {
                setActionUrl(e.target.value);
                if (urlError) setUrlError(undefined);
              }}
              placeholder="https://… or /erp/…"
              disabled={!canManage || publishing}
            />
          </Field>
          <Btn
            type="submit"
            variant="primary"
            loading={publishing}
            disabled={!canManage || publishing || !title.trim() || !message.trim()}
            icon={<MegaphoneIcon className="size-3.5" />}
          >
            Publish
          </Btn>
        </form>
      </ErpPanel>
      <PlatformCollection
        title="Announcements"
        label="announcements"
        empty="No announcements yet."
        read={announcements}
        terms={(row) => [row.title, row.message, row.severity]}
      >
        {(visible) => (
          <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
            {visible.map((item) => (
              <li
                key={item.id}
                className="flex flex-wrap items-start justify-between gap-2 p-3 text-sm"
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2 font-medium text-ink">
                    <span>{item.title}</span>
                    {item.severity && (
                      <Chip
                        tone={
                          item.severity === 'critical'
                            ? 'bad'
                            : item.severity === 'warning'
                              ? 'warn'
                              : 'muted'
                        }
                        icon={null}
                      >
                        {humanize(item.severity)}
                      </Chip>
                    )}
                  </div>
                  <p className="text-xs text-ink2">{item.message}</p>
                  {item.action_url && (
                    <a
                      href={item.action_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="mt-1 inline-block text-xs text-accent hover:underline"
                    >
                      {item.action_url}
                    </a>
                  )}
                </div>
                <Btn
                  size="xs"
                  variant="ghost"
                  disabled={!canManage || pendingFor('platform:announcements', item.id)}
                  icon={<Trash2Icon className="size-3" />}
                  onClick={() =>
                    void onConfirmRemoval(
                      {
                        title: `Remove ${item.title || 'this announcement'}?`,
                        body: 'Every workspace stops showing it at once.',
                        confirmLabel: 'Remove announcement',
                      },
                      {
                        resource: 'platform:announcements',
                        id: item.id,
                        execute: () => deletePlatformAnnouncement(item.id),
                        success: 'Announcement removed',
                        failure: 'Could not delete announcement',
                      },
                    )
                  }
                >
                  Remove
                </Btn>
              </li>
            ))}
          </ul>
        )}
      </PlatformCollection>
    </div>
  );
}
