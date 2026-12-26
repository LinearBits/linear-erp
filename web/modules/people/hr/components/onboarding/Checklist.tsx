import { useId, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { CheckIcon, ClipboardCheckIcon, Loader2Icon, PlusIcon, Trash2Icon } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  Meter,
  RADIUS_CTRL,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { createEntity, deleteEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Monogram } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useFocusRescue } from '@erp/components/focusRescue';
import { errorText } from '../../lib/errors';
import { profileLink } from '../../lib/links';
import {
  ONBOARDING_LINK_TYPE,
  TASK_DONE,
  TASK_OPEN,
  type ChecklistItem,
  type RosterEntry,
} from '../../lib/people';
import { missingPackItems, ROLE_ONBOARDING_PACKS } from './onboardingPacks';

/** One person's onboarding checklist: tick steps off, add or remove them, or take the standard ones. */
export function Checklist({
  entry,
  companyId,
  onChanged,
}: {
  readonly entry: RosterEntry;
  readonly companyId: string | undefined;
  readonly onChanged: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const canComplete = can('tasks:update');
  const canManage = can('employees:update');
  const canAdd = canManage && can('tasks:create') && Boolean(companyId);
  const canRemove = canManage && can('tasks:delete');
  const [title, setTitle] = useState('');
  const [packId, setPackId] = useState('standard');
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [removing, setRemoving] = useState<ChecklistItem | null>(null);
  const duplicateId = useId();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const standardRef = useRef<HTMLDivElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  useFocusRescue(listRef, { rows: 'li', fallback: headingRef });
  useFocusRescue(standardRef, { rows: 'li', fallback: headingRef });
  const armForm = useFocusRescue(formRef, { fallback: inputRef });
  const duplicate = entry.items.some(
    (item) => item.title.trim().toLowerCase() === title.trim().toLowerCase(),
  );

  const createItem = (text: string) =>
    createEntity('Task', {
      company_id: companyId,
      title: text,
      status: TASK_OPEN,
      linked_entity_type: ONBOARDING_LINK_TYPE,
      linked_entity_id: entry.person.id,
      linked_entity_name: entry.person.name,
    });

  const run = async (key: string, work: () => Promise<unknown>, fallback: string) => {
    setBusy(key);
    setError(null);
    try {
      await work();
      invalidateErpResources('entity:Task:');
      onChanged();
      return true;
    } catch (err) {
      setError(errorText(err, fallback));
      return false;
    } finally {
      setBusy(null);
    }
  };

  const toggle = (item: ChecklistItem) => {
    if (busy !== null) return;
    void run(
      item.id,
      () => updateEntity('Task', item.id, { status: item.done ? TASK_OPEN : TASK_DONE }),
      'Could not update the item.',
    );
  };

  const remove = async (item: ChecklistItem) => {
    const ok = await run(
      `del:${item.id}`,
      () => deleteEntity('Task', item.id),
      'Could not remove the item.',
    );
    if (ok) announce(`Removed “${item.title}” from the checklist`);
    setRemoving(null);
  };

  const add = async (event: FormEvent) => {
    event.preventDefault();
    const text = title.trim();
    if (!text || duplicate || !companyId || busy) return;
    const ok = await run('add', () => createItem(text), 'Could not add the item.');
    if (ok) {
      setTitle('');
      armForm(inputRef);
      toast.push(`Added to ${entry.person.name}'s checklist`, 'success');
    }
  };

  const standard = canAdd ? missingPackItems(packId, entry.items) : [];
  const activePack =
    ROLE_ONBOARDING_PACKS.find((p) => p.id === packId) ?? ROLE_ONBOARDING_PACKS[0]!;
  const addStandard = async (titles: readonly string[], key = 'standard') => {
    if (!companyId || busy || titles.length === 0) return;
    let added = 0;
    const ok = await run(
      key,
      async () => {
        // One at a time, so the checklist keeps the order the steps are listed in.
        for (const text of titles) {
          await createItem(text);
          added += 1;
        }
      },
      'Could not add the standard steps.',
    );
    if (!ok && added > 0) {
      invalidateErpResources('entity:Task:');
      onChanged();
      setError((message) =>
        `Added ${formatCount(added)} of ${countOf(titles.length, 'step')}. ${message ?? ''}`.trim(),
      );
    }
    if (ok)
      toast.push(
        titles.length === 1
          ? `Added to ${entry.person.name}'s checklist`
          : `${formatCount(titles.length)} standard steps added for ${entry.person.name}`,
        'success',
      );
  };

  const { done, total, percent } = entry.progress;
  return (
    <ErpStack className="p-[var(--erp-panel-pad,0.75rem)]">
      <div className="flex flex-wrap items-center gap-2">
        <Monogram name={entry.person.name} size="md" />
        <div className="min-w-0 flex-1">
          <h3
            ref={headingRef}
            tabIndex={-1}
            className={cn(chromeText.title, 'truncate text-ink outline-none')}
          >
            {entry.person.name}
          </h3>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[entry.person.title, entry.department].filter(Boolean).join(' · ') || 'No job title'}
          </p>
        </div>
        <Link
          to={profileLink(entry.person.id)}
          className={cn(
            chromeText.xs,
            focusRing,
            'font-medium text-[var(--eh-ink)] hover:underline',
          )}
        >
          Profile
        </Link>
      </div>
      <div className="flex items-center gap-2">
        <Meter
          value={percent}
          max={100}
          height={6}
          tone={total > 0 && done === total ? 'good' : 'accent'}
          label={`${formatPercent(percent, 0)} of onboarding done`}
        />
        <span className={cn(chromeText.xs, 'shrink-0 font-medium text-ink2 tabular-nums')}>
          {total > 0 ? `${formatCount(done)} of ${formatCount(total)} done` : 'No items yet'}
        </span>
      </div>
      {error && <ErpFormError>{error}</ErpFormError>}
      {total === 0 ? (
        <EmptyState
          icon={<ClipboardCheckIcon />}
          title="No checklist yet"
          hint={
            canAdd
              ? 'Add the steps this person needs: contract, accounts, equipment, training.'
              : 'HR adds onboarding steps here.'
          }
        />
      ) : (
        <ul
          ref={listRef}
          className="flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge"
        >
          {entry.items.map((item) => (
            <li key={item.id} className="flex min-w-0 items-center gap-2 px-2.5 py-2">
              <button
                tabIndex={0}
                type="button"
                role="checkbox"
                aria-checked={item.done}
                aria-label={item.title}
                aria-busy={busy === item.id || undefined}
                aria-disabled={busy === item.id || undefined}
                disabled={!canComplete || (busy !== null && busy !== item.id)}
                onClick={() => toggle(item)}
                className={cn(
                  focusRing,
                  RADIUS_CTRL,
                  'relative grid size-5 shrink-0 place-items-center border transition-colors after:absolute after:-inset-1.5 motion-reduce:transition-none disabled:cursor-not-allowed',
                  item.done
                    ? 'border-transparent bg-[var(--eh)] text-[var(--eh-contrast)]'
                    : 'border-edge2 bg-panel hover:border-[var(--eh)]',
                )}
              >
                {busy === item.id ? (
                  <Loader2Icon
                    aria-hidden="true"
                    className="size-3 animate-spin motion-reduce:animate-none"
                  />
                ) : (
                  item.done && <CheckIcon aria-hidden="true" className="size-3.5" />
                )}
              </button>
              <span
                className={cn(
                  chromeText.sm,
                  'min-w-0 flex-1 break-words',
                  item.done ? 'text-ink3 line-through' : 'text-ink',
                )}
              >
                {item.title}
              </span>
              {canRemove && (
                <button
                  tabIndex={0}
                  type="button"
                  aria-label={`Remove ${item.title}`}
                  disabled={busy !== null}
                  onClick={() => setRemoving(item)}
                  className={cn(
                    focusRing,
                    RADIUS_CTRL,
                    'grid size-8 shrink-0 place-items-center text-ink3 hover:bg-badbg hover:text-bad disabled:opacity-50',
                  )}
                >
                  <Trash2Icon aria-hidden="true" className="size-3.5" />
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {canAdd && (
        <div ref={standardRef} className="flex flex-col gap-1.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className={cn(chromeText.xs, 'font-medium text-ink3')}>
              {packId === 'standard' ? 'Standard steps' : `${activePack.label} template`}
            </span>
            {standard.length > 1 && (
              <Btn
                size="xs"
                variant="ghost"
                icon={<PlusIcon className="size-3" />}
                disabled={busy !== null && busy !== 'standard'}
                loading={busy === 'standard'}
                onClick={() => void addStandard(standard)}
              >
                {`Add all ${formatCount(standard.length)}`}
              </Btn>
            )}
          </div>
          <div role="group" aria-label="Onboarding role templates" className="flex flex-wrap gap-1">
            {ROLE_ONBOARDING_PACKS.map((pack) => {
              const selected = pack.id === packId;
              return (
                <button
                  tabIndex={0}
                  key={pack.id}
                  type="button"
                  aria-pressed={selected}
                  onClick={() => setPackId(pack.id)}
                  className={cn(
                    chromeText.xs,
                    RADIUS_CTRL,
                    focusRing,
                    'border px-2 py-0.5 font-medium transition-colors',
                    selected
                      ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                      : 'border-edge bg-panel2 text-ink3 hover:text-ink',
                  )}
                >
                  {pack.label}
                </button>
              );
            })}
          </div>
          {standard.length > 0 ? (
            <ul className="flex flex-wrap gap-1.5">
              {standard.map((title) => {
                const key = `step:${title}`;
                const adding = busy === key;
                return (
                  <li key={title}>
                    <button
                      tabIndex={0}
                      type="button"
                      aria-busy={adding || undefined}
                      aria-disabled={adding || undefined}
                      disabled={busy !== null && !adding}
                      onClick={() => void addStandard([title], key)}
                      className={cn(
                        chromeText.xs,
                        focusRing,
                        'inline-flex items-center gap-1 rounded-full border border-dashed border-edge2 px-2 py-0.5 text-ink2 hover:border-[var(--eh)] hover:text-ink disabled:opacity-50',
                      )}
                    >
                      {adding ? (
                        <Loader2Icon
                          aria-hidden="true"
                          className="size-3 animate-spin motion-reduce:animate-none"
                        />
                      ) : (
                        <PlusIcon aria-hidden="true" className="size-3" />
                      )}
                      {title}
                    </button>
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              All {activePack.label.toLowerCase()} template steps are on this checklist.
            </p>
          )}
        </div>
      )}
      {canAdd && (
        <form ref={formRef} onSubmit={(e) => void add(e)} className="flex items-start gap-2">
          <div className="min-w-0 flex-1">
            <TextInput
              ref={inputRef}
              aria-label="New checklist item"
              placeholder="e.g. Set up work email"
              autoComplete="off"
              value={title}
              maxLength={200}
              onChange={(e) => setTitle(e.target.value)}
              aria-invalid={duplicate && title.trim() !== ''}
              aria-describedby={duplicate && title.trim() !== '' ? duplicateId : undefined}
            />
            {duplicate && title.trim() !== '' && (
              <p id={duplicateId} className={cn(chromeText.xs, 'mt-1 text-warn')}>
                That item is already on the list.
              </p>
            )}
          </div>
          <Btn
            type="submit"
            variant="primary"
            icon={<PlusIcon className="size-3.5" />}
            disabled={!title.trim() || duplicate || (busy !== null && busy !== 'add')}
            loading={busy === 'add'}
          >
            Add
          </Btn>
        </form>
      )}
      {!canComplete && total > 0 && (
        <p className={cn(chromeText.xs, 'text-ink3')}>Ticking items off needs task edit access.</p>
      )}
      <ConfirmDialog
        open={removing !== null}
        title="Remove this step?"
        body={
          removing
            ? `“${removing.title}” comes off ${entry.person.name}'s checklist and out of the company's tasks.`
            : ''
        }
        confirmLabel="Remove step"
        busy={busy !== null && busy.startsWith('del:')}
        onConfirm={() => {
          if (removing) void remove(removing);
        }}
        onClose={() => setRemoving(null)}
      />
    </ErpStack>
  );
}
