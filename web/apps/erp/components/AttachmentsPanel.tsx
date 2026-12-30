import { useId, useRef, useState, type DragEvent, type FormEvent } from 'react';
import {
  DownloadIcon,
  FileTextIcon,
  ImageIcon,
  Link2Icon,
  PaperclipIcon,
  Trash2Icon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { dayMediumLabel, dayOfInstant } from '@erp/kit/days';
import {
  addAttachment,
  ATTACHMENT_ACCEPT,
  attachmentsKey,
  listAttachments,
  newUploadId,
  openAttachment,
  readAttachment,
  removeAttachment,
  saveBlob,
  type Attachment,
  type RecordFiles,
} from '@erp-platform/api/attachments';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { fileSizeLabel } from '../kit/fileSize';
import { matchTerms } from '../kit/termSearch';
import { SearchField } from './HubParts';
import { LoadFailed } from './CommerceBlocks';
import { ErpFormError } from './ErpFormError';

const messageOf = (error: unknown, fallback: string): string =>
  error instanceof Error && error.message ? error.message : fallback;

interface Upload {
  readonly file: File;
  readonly uploadId: string;
}

/**
 * The files kept with one record: what is there, adding one, opening or saving
 * one, and removing one with a reason. Only people who may open the record see
 * them, and only people who may change it add or remove them.
 *
 * Nothing is drawn for a reader when the record has no files, unless `always`.
 */
export function AttachmentsPanel({
  entity,
  recordId,
  title = 'Files',
  kind = 'file',
  emptyText = 'No files are kept with this record yet.',
  addLabel = 'Add file',
  always = false,
  links = [],
  onChanged,
  className,
}: {
  readonly entity: string;
  readonly recordId: string;
  readonly title?: string | undefined;
  readonly kind?: 'file' | 'receipt' | undefined;
  readonly emptyText?: string | undefined;
  readonly addLabel?: string | undefined;
  readonly always?: boolean | undefined;
  /** Documents written on the record as web addresses, listed after its files. */
  readonly links?: readonly string[] | undefined;
  readonly onChanged?: (() => void) | undefined;
  readonly className?: string | undefined;
}) {
  const toast = useToast();
  const headingId = useId();
  const input = useRef<HTMLInputElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const [adding, setAdding] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [query, setQuery] = useState('');
  const [retry, setRetry] = useState<{ key: string; uploads: Upload[] } | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [removing, setRemoving] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const key = attachmentsKey(entity, recordId);
  const files = useErpResource<RecordFiles>(key, (signal) =>
    listAttachments(entity, recordId, signal),
  );
  const data = files.data;

  // A record type that keeps no files answers "not found".
  if (!data && files.errorStatus === 404) return null;
  if (data && !Array.isArray(data.items)) return null;
  const empty = data?.items.length === 0 && links.length === 0;
  if (!always && empty && !data.can_add && !data.refused) return null;

  const changed = () => {
    invalidateErpResources(key);
    onChanged?.();
  };

  const matches = matchTerms(query);
  const visible =
    data?.items.filter((file) => matches(file.file_name, file.uploaded_by ?? '')) ?? [];
  const canAdd = !!data?.can_add && !data.refused;
  const upload = async (picked: readonly Upload[]) => {
    if (picked.length === 0 || !data || !canAdd || adding) return;
    setError(null);
    setAdding(true);
    const failed: string[] = [];
    const missed: Upload[] = [];
    for (const item of picked) {
      const { file, uploadId } = item;
      if (!file.size) {
        failed.push(`${file.name}: the file is empty.`);
        continue;
      }
      if (file.size > data.max_bytes) {
        failed.push(`${file.name}: a file can be up to ${fileSizeLabel(data.max_bytes)}.`);
        continue;
      }
      try {
        await addAttachment(entity, recordId, file, { kind, uploadId });
      } catch (err) {
        missed.push(item);
        failed.push(`${file.name}: ${messageOf(err, 'it could not be added.')}`);
      }
    }
    setAdding(false);
    setRetry(missed.length ? { key, uploads: missed } : null);
    const kept = picked.length - failed.length;
    if (kept > 0) {
      setQuery('');
      toast.push(kept === 1 ? 'File added' : `${kept} files added`, 'success');
      onChanged?.();
    }
    if (failed.length > 0) setError(failed.join(' '));
  };

  const pick = (files: FileList | null) =>
    void upload(Array.from(files ?? [], (file) => ({ file, uploadId: newUploadId() })));
  const dragOver = (event: DragEvent<HTMLElement>) => {
    if (!event.dataTransfer.types.includes('Files')) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = canAdd && !adding ? 'copy' : 'none';
    setDragging(canAdd && !adding);
  };

  const run = async (file: Attachment, work: () => Promise<void>) => {
    setError(null);
    setBusyId(file.id);
    try {
      await work();
    } catch (err) {
      setError(`${file.file_name}: ${messageOf(err, 'it could not be opened.')}`);
    } finally {
      setBusyId(null);
    }
  };

  return (
    <section
      aria-labelledby={headingId}
      aria-busy={files.loading || adding}
      className={cn(
        className,
        dragging && 'rounded-[var(--radius)] bg-surface-200 ring-2 ring-accent',
      )}
      onDragOver={dragOver}
      onDragLeave={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDragging(false);
      }}
      onDrop={(event) => {
        if (!event.dataTransfer.files.length) return;
        event.preventDefault();
        setDragging(false);
        pick(event.dataTransfer.files);
      }}
    >
      <div className="flex min-h-9 flex-wrap items-center justify-between gap-2">
        <h3
          id={headingId}
          className={cn(chromeText.sm, 'flex items-center gap-1.5 font-medium text-ink2')}
        >
          <PaperclipIcon className="size-3.5" aria-hidden="true" />
          {title}
          {data && data.items.length > 0 ? ` (${data.items.length})` : ''}
        </h3>
        {canAdd && (
          <>
            <Btn
              ref={addButton}
              size="xs"
              variant="ghost"
              loading={adding}
              onClick={() => input.current?.click()}
            >
              {adding ? 'Adding…' : dragging ? 'Drop files here' : addLabel}
            </Btn>
            <input
              ref={input}
              type="file"
              multiple
              accept={ATTACHMENT_ACCEPT}
              aria-label={addLabel}
              tabIndex={-1}
              className="sr-only"
              onChange={(event) => {
                pick(event.target.files);
                event.target.value = '';
              }}
            />
          </>
        )}
      </div>
      {error && <ErpFormError className="mb-2">{error}</ErpFormError>}
      {canAdd && retry?.key === key && (
        <div className="mb-2 flex flex-wrap gap-2">
          <Btn
            size="xs"
            variant="quiet"
            disabled={adding}
            onClick={() => void upload(retry.uploads)}
          >
            Retry failed uploads ({retry.uploads.length})
          </Btn>
          <Btn size="xs" variant="ghost" disabled={adding} onClick={() => setRetry(null)}>
            Dismiss
          </Btn>
        </div>
      )}
      {data && !data.refused && (data.items.length > 1 || query) && (
        <SearchField
          label="Find files"
          placeholder="File name or uploader"
          value={query}
          onChange={setQuery}
          onClear={() => setQuery('')}
          className="mb-2"
        />
      )}
      {files.error && !data ? (
        <LoadFailed what="the files" error={files.error} onRetry={files.reload} />
      ) : !data ? (
        <div role="status" aria-label="Loading files">
          <Skeleton className="h-10 w-full" />
        </div>
      ) : data.refused ? (
        <p className={cn(chromeText.xs, 'text-ink3')}>{data.refused}</p>
      ) : empty ? (
        <p className={cn(chromeText.xs, 'text-ink3')}>{emptyText}</p>
      ) : (
        <ul className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0">
          {visible.length === 0 && data.items.length > 0 && (
            <li role="status" className={cn(chromeText.sm, 'px-2.5 py-2 text-ink3')}>
              No files match this search.
            </li>
          )}
          {visible.map((file) => (
            <FileRow
              key={file.id}
              file={file}
              busy={busyId === file.id}
              canRemove={data.can_remove && file.kind !== 'issued'}
              removing={removing === file.id}
              onOpen={() => void run(file, () => openAttachment(file))}
              onSave={() =>
                void run(file, async () => saveBlob(await readAttachment(file.id), file.file_name))
              }
              onAskRemove={(ask) => setRemoving(ask ? file.id : null)}
              onRemoved={() => {
                setRemoving(null);
                toast.push('File removed', 'success');
                changed();
                addButton.current?.focus();
              }}
            />
          ))}
          {links.map((url, i) => (
            <li key={url} className="flex items-center gap-2 px-2.5 py-1.5">
              <Link2Icon className="size-4 shrink-0 text-ink3" aria-hidden="true" />
              <a
                href={url}
                target="_blank"
                rel="noopener noreferrer"
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'rounded font-medium text-ink hover:underline',
                )}
              >
                Linked document {i + 1}
                <span className="sr-only"> (opens in a new tab)</span>
              </a>
            </li>
          ))}
        </ul>
      )}
      {data?.keep_reason && data.items.length > 0 && (
        <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>{data.keep_reason}</p>
      )}
    </section>
  );
}

function FileRow({
  file,
  busy,
  canRemove,
  removing,
  onOpen,
  onSave,
  onAskRemove,
  onRemoved,
}: {
  readonly file: Attachment;
  readonly busy: boolean;
  readonly canRemove: boolean;
  readonly removing: boolean;
  readonly onOpen: () => void;
  readonly onSave: () => void;
  readonly onAskRemove: (ask: boolean) => void;
  readonly onRemoved: () => void;
}) {
  const [reason, setReason] = useState('');
  const [sending, setSending] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const Icon = (file.content_type ?? '').startsWith('image/') ? ImageIcon : FileTextIcon;
  const added = [
    file.kind === 'issued' ? 'As issued' : '',
    fileSizeLabel(file.size_bytes),
    dayMediumLabel(dayOfInstant(file.created_at) ?? ''),
    file.uploaded_by,
  ].filter(Boolean);

  const remove = async (event: FormEvent) => {
    event.preventDefault();
    if (sending) return;
    if (!reason.trim()) {
      setProblem('Say why the file is removed.');
      return;
    }
    setSending(true);
    setProblem(null);
    try {
      await removeAttachment(file.id, reason.trim());
      onRemoved();
    } catch (err) {
      setProblem(messageOf(err, 'The file could not be removed.'));
      setSending(false);
    }
  };

  return (
    <li className="px-2.5 py-1.5">
      <div className="flex items-center gap-2">
        <Icon className="size-4 shrink-0 text-ink3" aria-hidden="true" />
        <div className="min-w-0 flex-1">
          <button
            type="button"
            tabIndex={0}
            disabled={busy}
            onClick={onOpen}
            className={cn(
              chromeText.sm,
              focusRing,
              'block max-w-full truncate rounded text-start font-medium text-ink hover:underline pointer-coarse:min-h-11',
            )}
          >
            <bdi>{file.file_name}</bdi>
          </button>
          <p className={cn(chromeText.xs, 'm-0 truncate text-ink3')}>{added.join(' · ')}</p>
        </div>
        <Btn
          size="xs"
          variant="ghost"
          loading={busy}
          aria-label={`Download ${file.file_name}`}
          icon={<DownloadIcon className="size-3.5" />}
          onClick={onSave}
        />
        {canRemove && (
          <Btn
            size="xs"
            variant="ghost"
            aria-label={`Remove ${file.file_name}`}
            aria-expanded={removing}
            icon={<Trash2Icon className="size-3.5" />}
            onClick={() => onAskRemove(!removing)}
          />
        )}
      </div>
      {removing && canRemove && (
        <form noValidate onSubmit={(event) => void remove(event)} className="mt-1.5 space-y-1.5">
          <Field
            label="Why is it removed?"
            required
            error={problem ?? undefined}
            hint="The reason is kept in the record's history. The file is deleted after 30 days."
          >
            <TextInput
              autoFocus
              value={reason}
              maxLength={500}
              onChange={(event) => {
                setReason(event.target.value);
                setProblem(null);
              }}
            />
          </Field>
          <div className="flex justify-end gap-1.5">
            <Btn size="xs" variant="ghost" disabled={sending} onClick={() => onAskRemove(false)}>
              Keep it
            </Btn>
            <Btn size="xs" variant="danger" type="submit" loading={sending}>
              Remove file
            </Btn>
          </div>
        </form>
      )}
    </li>
  );
}
