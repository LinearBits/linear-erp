import { useRef, useState, type FormEvent } from 'react';
import { CopyIcon, Link2Icon, Share2Icon, Trash2Icon, UserPlusIcon } from 'lucide-react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  PillChoiceGroup,
  RADIUS_CTRL,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { formatDateTime } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  addShareMember,
  getSharing,
  LINK_LIFETIMES,
  linkExpiry,
  removeShareMember,
  setShareLink,
  setShareMemberRole,
  setShareVisibility,
  SHARE_VISIBILITIES,
  shareUrl,
  type LinkLifetime,
  type ShareRole,
  type ShareSettings,
  type ShareVisibility,
} from '../lib/sharing';
import { errorMessage } from '../lib/workflowApi';

const SELECT_CLS = cn(INPUT_CLS, 'erp-select');

/**
 * Who can see a workflow: the company, named people as editors or viewers,
 * and a read-only link while it is public. Every change saves at once and
 * the server answers with the whole sharing state.
 */
export function ShareSheet({
  workflow,
  onClose,
}: {
  readonly workflow: { readonly id: string; readonly name: string } | null;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  // The server lets only workflow managers make a workflow public or turn its link on.
  const mayPublish = useErpCan()('workflows:manage');
  const [saveError, setSaveError] = useState<{
    readonly id: string;
    readonly message: string;
  } | null>(null);
  const [openSeq, setOpenSeq] = useState(0);
  const [busy, setBusy] = useState(false);
  const [adding, setAdding] = useState(false);
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<ShareRole>('viewer');
  const [lifetime, setLifetime] = useState<LinkLifetime>('7d');
  const id = workflow?.id ?? '';
  const [openId, setOpenId] = useState(id);
  let activeSeq = openSeq;
  if (openId !== id) {
    setOpenId(id);
    if (id) {
      activeSeq = openSeq + 1;
      setOpenSeq(activeSeq);
    }
    setBusy(false);
    setAdding(false);
    setSaveError(null);
    setEmail('');
    setRole('viewer');
  }
  const latestSheetRef = useRef({ id, seq: activeSeq });
  latestSheetRef.current = { id, seq: activeSeq };
  const sharingQuery = useErpResource<ShareSettings>(
    id ? `workflow:sharing:${id}:${activeSeq}` : null,
    (signal) => getSharing(id, signal),
  );
  const settings = sharingQuery.data ?? null;
  const loadError = sharingQuery.error
    ? errorMessage(new Error(sharingQuery.error), 'Could not read the sharing.')
    : null;
  const error = saveError?.id === id ? saveError.message : null;
  const peopleRef = useRef<HTMLUListElement>(null);
  const peopleHeading = useRef<HTMLHeadingElement>(null);
  const emailRef = useRef<HTMLInputElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  useFocusRescue(peopleRef, { fallback: peopleHeading });

  const apply = async (change: () => Promise<ShareSettings>, done?: string): Promise<boolean> => {
    const target = id;
    const requestSeq = activeSeq;
    const isCurrent = () =>
      latestSheetRef.current.id === target && latestSheetRef.current.seq === requestSeq;
    setBusy(true);
    setSaveError(null);
    try {
      const next = await change();
      if (!isCurrent()) return false;
      void sharingQuery.mutateOptimistic(next, () => Promise.resolve(next), { revalidate: false });
      if (done) toast.push(done, 'success');
      return true;
    } catch (err) {
      if (isCurrent()) {
        setSaveError({ id: target, message: errorMessage(err, 'Could not save the sharing.') });
      }
      return false;
    } finally {
      if (isCurrent()) setBusy(false);
    }
  };

  const add = (event: FormEvent) => {
    event.preventDefault();
    const address = email.trim();
    if (!address || busy) return;
    setAdding(true);
    void apply(() => addShareMember(id, address, role), `Shared with ${address}`).then((ok) => {
      setAdding(false);
      if (!ok) return;
      setEmail('');
      if (document.activeElement === addRef.current) emailRef.current?.focus();
    });
  };

  const link = settings?.token ? shareUrl(settings.token, window.location.origin) : '';
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(link);
      toast.push('Link copied', 'success');
    } catch {
      toast.push('Copy the link from the box instead.', 'error');
    }
  };

  return (
    <ErpDialog
      open={workflow !== null}
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <Share2Icon className="size-4" aria-hidden="true" />
        </span>
      }
      onClose={onClose}
      dirty={email.trim() !== ''}
      busy={busy || adding}
      title={`Share ${workflow?.name ?? 'workflow'}`}
      subtitle="Sharing lets people see the workflow; running it still needs workflow access."
      className="md:max-w-[min(64rem,calc(100vw-2rem))]"
      footer={<ErpDialogCancel>Done</ErpDialogCancel>}
    >
      {error && (
        <div className="border-b border-border-default px-4 py-2.5 sm:px-5">
          <ErpFormError>{error}</ErpFormError>
        </div>
      )}
      {!settings ? (
        <div className="p-4 sm:p-5">
          {loadError ? (
            <LoadFailed
              title="The sharing could not be read"
              error={loadError}
              onRetry={() => sharingQuery.reload()}
            />
          ) : (
            <ErpStack tight aria-busy="true">
              <Skeleton className="h-8" ariaLabel="Loading the sharing" />
              <Skeleton className="h-24" />
            </ErpStack>
          )}
        </div>
      ) : (
        <div className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default md:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] md:divide-x md:divide-y-0 md:overflow-hidden">
          <div className="flex min-w-0 flex-col gap-4 p-4 sm:p-5 md:overflow-y-auto">
            <ErpStack as="section" tight>
              <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Who can see it</h3>
              <Segments<ShareVisibility>
                label="Who can see it"
                options={SHARE_VISIBILITIES.map((option) =>
                  option.value === 'public' && !mayPublish ? { ...option, disabled: true } : option,
                )}
                value={settings.visibility}
                onChange={(next) => {
                  if (!busy) void apply(() => setShareVisibility(id, next), 'Sharing updated');
                }}
              />
              {settings.visibility !== 'public' && settings.linkEnabled === false && (
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  {mayPublish
                    ? 'A read-only link is available while anyone with the link may see it.'
                    : 'Only a workflow manager can share it by link.'}
                </p>
              )}
            </ErpStack>

            {settings.visibility === 'public' && (
              <ErpStack
                as="section"
                tight
                className="rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] p-3"
              >
                <h3
                  className={cn(chromeText.sm, 'flex items-center gap-1.5 font-semibold text-ink')}
                >
                  <Link2Icon aria-hidden="true" className="size-4 text-[var(--eh-ink)]" />
                  Read-only link
                </h3>
                {settings.linkEnabled ? (
                  <>
                    {link ? (
                      <span className="flex gap-1.5">
                        <TextInput
                          readOnly
                          value={link}
                          aria-label="Share link"
                          onFocus={(e) => e.target.select()}
                        />
                        <Btn
                          variant="ghost"
                          icon={<CopyIcon aria-hidden="true" className="size-3.5" />}
                          onClick={() => void copy()}
                        >
                          Copy
                        </Btn>
                      </span>
                    ) : (
                      <p className={cn(chromeText.xs, 'text-ink3')}>
                        The link is on. Only editors see it.
                      </p>
                    )}
                    <p className={cn(chromeText.xs, 'text-ink3')}>
                      {settings.linkExpiresAt
                        ? `Stops working ${formatDateTime(settings.linkExpiresAt) || settings.linkExpiresAt}.`
                        : 'Works until it is turned off.'}{' '}
                      Recipients sign in to LinearBits to open it.
                    </p>
                    <Btn
                      variant="quiet"
                      className="self-start"
                      disabled={busy}
                      onClick={() => void apply(() => setShareLink(id, false), 'Link turned off')}
                    >
                      Turn the link off
                    </Btn>
                  </>
                ) : !mayPublish ? (
                  <p className={cn(chromeText.xs, 'text-ink3')}>
                    Only a workflow manager can turn the link on.
                  </p>
                ) : (
                  <div className="flex flex-wrap items-end gap-2">
                    <Field label="Link works for" dense>
                      <select
                        className={SELECT_CLS}
                        value={lifetime}
                        onChange={(e) => setLifetime(e.target.value as LinkLifetime)}
                      >
                        {LINK_LIFETIMES.map((l) => (
                          <option key={l.value} value={l.value}>
                            {l.label}
                          </option>
                        ))}
                      </select>
                    </Field>
                    <Btn
                      variant="primary"
                      disabled={busy}
                      onClick={() =>
                        void apply(
                          () => setShareLink(id, true, linkExpiry(lifetime, new Date())),
                          'Link turned on',
                        )
                      }
                    >
                      Create link
                    </Btn>
                  </div>
                )}
              </ErpStack>
            )}
          </div>

          <ErpStack
            as="section"
            tight
            className="min-w-0 bg-surface-75/35 p-4 sm:p-5 md:overflow-y-auto"
          >
            <h3
              ref={peopleHeading}
              tabIndex={-1}
              className={cn(chromeText.sm, 'font-semibold text-ink outline-none')}
            >
              People
            </h3>
            <form className="flex flex-wrap items-end gap-2" onSubmit={add}>
              <Field label="Email of a workspace member" dense className="min-w-48 flex-1">
                <TextInput
                  ref={emailRef}
                  type="email"
                  autoComplete="off"
                  value={email}
                  placeholder="name@company.com"
                  onChange={(e) => setEmail(e.target.value)}
                />
              </Field>
              <div className="flex flex-col gap-1">
                <span id="share-role-label" className={cn(chromeText.xs, 'font-medium text-ink2')}>
                  As
                </span>
                <PillChoiceGroup<ShareRole>
                  aria-labelledby="share-role-label"
                  value={role}
                  onChange={setRole}
                  showIndicator={false}
                  options={[
                    { value: 'viewer', label: 'Viewer' },
                    { value: 'editor', label: 'Editor' },
                  ]}
                />
              </div>
              <Btn
                ref={addRef}
                type="submit"
                variant="primary"
                icon={<UserPlusIcon aria-hidden="true" className="size-3.5" />}
                loading={adding}
                disabled={(busy && !adding) || !email.trim()}
              >
                Add
              </Btn>
            </form>
            {settings.members.length === 0 ? (
              <p className={cn(chromeText.xs, 'text-ink3')}>Nobody added by name yet.</p>
            ) : (
              <ul ref={peopleRef} className="flex flex-col gap-1" aria-label="People with access">
                {settings.members.map((member) => (
                  <li
                    key={member.userId}
                    className="flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel px-2.5 py-2"
                  >
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                        {member.name}
                      </span>
                      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                        {member.email}
                      </span>
                    </span>
                    {member.role === 'owner' ? (
                      <span className={cn(chromeText.xs, 'font-medium text-ink3')}>Owner</span>
                    ) : (
                      <>
                        <select
                          aria-label={`Role of ${member.name}`}
                          className={cn(SELECT_CLS, 'w-28')}
                          value={member.role}
                          disabled={busy}
                          onChange={(e) =>
                            void apply(() =>
                              setShareMemberRole(id, member.userId, e.target.value as ShareRole),
                            )
                          }
                        >
                          <option value="viewer">Viewer</option>
                          <option value="editor">Editor</option>
                        </select>
                        <button
                          tabIndex={busy ? -1 : 0}
                          type="button"
                          data-row-key={member.userId}
                          aria-label={`Remove ${member.name}`}
                          title="Remove"
                          disabled={busy}
                          onClick={() =>
                            void apply(
                              () => removeShareMember(id, member.userId),
                              `${member.name} removed`,
                            )
                          }
                          className={cn(
                            focusRing,
                            RADIUS_CTRL,
                            'grid size-7 place-items-center text-ink3 hover:bg-panel2 hover:text-bad disabled:opacity-40',
                          )}
                        >
                          <Trash2Icon aria-hidden="true" className="size-3.5" />
                        </button>
                      </>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </ErpStack>
        </div>
      )}
    </ErpDialog>
  );
}
