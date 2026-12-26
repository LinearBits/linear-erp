import { useEffect, useState } from 'react';
import { ArchiveIcon, DownloadIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpFormError } from '@erp/components/ErpFormError';
import {
  copyContents,
  isBeingMade,
  requestWorkspaceCopy,
  useWorkspaceCopies,
  WORKSPACE_COPIES_KEY,
  workspaceCopyLink,
  type WorkspaceCopy,
} from '../lib/workspaceCopy';
import { errorText, formatDateTime } from '../lib/format';
import { SettingsSection, SettingsSkeleton } from '../components/SettingsSection';

const POLL_MS = 5_000;

const STATUS: Readonly<
  Record<WorkspaceCopy['status'], { label: string; tone: 'accent' | 'good' | 'bad' | 'muted' }>
> = {
  queued: { label: 'Waiting to start', tone: 'accent' },
  running: { label: 'Being made', tone: 'accent' },
  ready: { label: 'Ready', tone: 'good' },
  failed: { label: 'Failed', tone: 'bad' },
  expired: { label: 'Expired', tone: 'muted' },
};

function CopyRow({ copy }: { readonly copy: WorkspaceCopy }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const status = STATUS[copy.status];

  const download = async () => {
    setBusy(true);
    setError(null);
    try {
      window.location.assign(await workspaceCopyLink(copy.id));
    } catch (err) {
      setError(errorText(err, 'The download did not start.'));
    } finally {
      setBusy(false);
    }
  };

  const detail =
    copy.status === 'failed'
      ? 'It could not be made. Try again, and contact support if it fails again.'
      : copy.status === 'expired'
        ? 'The file was removed. Make a new copy to download one.'
        : [
            copyContents(copy),
            copy.expires_at ? `Can be downloaded until ${formatDateTime(copy.expires_at)}` : '',
          ]
            .filter(Boolean)
            .join('. ');

  return (
    <li className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center">
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className={cn(chromeText.sm, 'font-medium text-ink')}>
            {formatDateTime(copy.created_at)}
          </span>
          <Chip tone={status.tone} icon={null}>
            {status.label}
          </Chip>
        </div>
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {[detail, copy.requested_by ? `Asked for by ${copy.requested_by}` : '']
            .filter(Boolean)
            .join('. ')}
        </p>
        {copy.status === 'ready' && !!copy.files_missing && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            {copy.files_missing === 1 ? '1 file' : `${copy.files_missing} files`} could not be read.
            manifest.json in the copy names what is missing.
          </p>
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
      </div>
      {copy.status === 'ready' && (
        <Btn
          variant="quiet"
          loading={busy}
          aria-label={`Download the copy of ${formatDateTime(copy.created_at)}`}
          icon={<DownloadIcon className="size-3.5" />}
          onClick={() => void download()}
        >
          Download
        </Btn>
      )}
    </li>
  );
}

/** The owner's full copy of the workspace: every record as CSV, and every file. */
export function WorkspaceCopySection() {
  const toast = useToast();
  const list = useWorkspaceCopies();
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const copies = list.data?.copies;
  const working = copies?.some(isBeingMade) ?? false;
  const { reload } = list;

  useEffect(() => {
    if (!working) return undefined;
    const timer = window.setInterval(reload, POLL_MS);
    return () => window.clearInterval(timer);
  }, [working, reload]);

  const ask = async () => {
    setAsking(true);
    setError(null);
    try {
      await requestWorkspaceCopy();
      toast.push('The copy is being made. You can leave this page.', 'success');
      invalidateErpResources(WORKSPACE_COPIES_KEY);
    } catch (err) {
      setError(errorText(err, 'The copy could not be started.'));
    } finally {
      setAsking(false);
    }
  };

  return (
    <SettingsSection
      title="Copy of the whole workspace"
      icon={ArchiveIcon}
      description="A ZIP file with every record of every company as spreadsheets, and all attached files. Passwords and keys are left out. It holds pay, bank and customer details, so keep it somewhere safe."
    >
      {list.error && !copies ? (
        <LoadFailed
          bare
          title="Your copies could not load"
          error={list.error}
          onRetry={list.reload}
        />
      ) : !copies ? (
        <SettingsSkeleton />
      ) : (
        <>
          {copies.length > 0 ? (
            <ul className="divide-y divide-border-muted" aria-label="Copies of the workspace">
              {copies.map((copy) => (
                <CopyRow key={copy.id} copy={copy} />
              ))}
            </ul>
          ) : (
            <p className={cn(chromeText.sm, 'text-ink3')}>
              No copy has been made yet. A small shop takes about a minute.
            </p>
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
          <div>
            <Btn loading={asking} disabled={working} onClick={() => void ask()}>
              {working ? 'A copy is being made' : 'Make a copy'}
            </Btn>
          </div>
        </>
      )}
    </SettingsSection>
  );
}
