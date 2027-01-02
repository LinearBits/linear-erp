import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { callErpFunction, createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useEdited } from '@erp/hooks/useEdited';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { linesForMatch, matchTotals, ruleText } from '../lib/bankMatch';
import type { BankLedgerLine, BankStatementLine } from '../lib/bankStatement';
import { useBankReview } from './BankReviewPaging';
import { Notice } from './Notice';
import { PostToAccountSelect, useBankChargesAccount } from './PostToAccountSelect';

export interface SheetFormState {
  readonly submit: string;
  readonly busy: boolean;
  readonly dirty: boolean;
}

export interface SheetFormProps {
  readonly formId: string;
  readonly decimals: number;
  readonly money: (value: number) => string;
  /** What the sheet around the form needs: its submit label, and whether it saves or holds edits. */
  readonly onState: (state: SheetFormState) => void;
  readonly onSaved: () => void;
}

/**
 * Matches a statement line to the ledger lines it is made of
 * (`matchBankStatementLines`): one, several, or none, posting what they leave
 * (the bank's fee, interest) to an account.
 */
export function MatchLinesForm({
  line,
  open,
  ledgerPeriod,
  formId,
  decimals,
  money,
  onState,
  onSaved,
}: SheetFormProps & {
  readonly line: BankStatementLine;
  readonly open: readonly BankLedgerLine[];
  readonly ledgerPeriod?: { from: string; to: string } | undefined;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const [chosen, setChosen] = useState<ReadonlyMap<string, BankLedgerLine>>(new Map());
  const [search, setSearch] = useState('');
  const [account, setAccount] = useState<string | null>(null);
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [accountError, setAccountError] = useState(false);
  const [remember, setRemember] = useState(false);
  const [text, setText] = useState(() => ruleText(line));
  const dirty = useEdited([...chosen.keys()], account, note, remember, text);
  const bankCharges = useBankChargesAccount();

  const { recon, ledgerPager, request } = useBankReview(
    ledgerPeriod ? { account_id: line.account_id, ...ledgerPeriod } : null,
    'all',
    search,
    true,
  );
  const available = ledgerPeriod ? (recon.data?.ledger_lines ?? []) : open;
  const lines = useMemo(() => linesForMatch(available, line, search), [available, line, search]);
  const picked = useMemo(() => [...chosen.values()], [chosen]);
  const checking = Boolean(
    ledgerPeriod && (recon.loading || search.trim() !== request?.ledger_search),
  );
  const { chosen: total, difference } = matchTotals(line.amount, picked, decimals);
  const whole = picked.length === 0;
  const saysText = text.trim().length >= 3;
  const postTo = account ?? (difference < 0 ? bankCharges : '');
  const submitLabel =
    picked.length === 0
      ? 'Post and match'
      : difference === 0
        ? 'Match'
        : 'Match and post the difference';

  useEffect(
    () => onState({ submit: submitLabel, busy, dirty }),
    [onState, submitLabel, busy, dirty],
  );
  useEffect(() => {
    if (accountError) focusFirstInvalid(formRef.current);
  }, [accountError]);

  const toggle = (entry: BankLedgerLine) =>
    setChosen((current) => {
      const next = new Map(current);
      if (!next.delete(entry.ledger_id)) next.set(entry.ledger_id, entry);
      return next;
    });

  // The line is posted by now, so a rule that does not save is only reported.
  const saveRule = async () => {
    try {
      await createEntity('BankRule', {
        name: text.trim(),
        match_text: text.trim(),
        direction: line.amount < 0 ? 'out' : 'in',
        account_id: line.account_id,
        target_account_id: postTo,
        note: note.trim(),
        is_active: true,
      });
      invalidateErpResources('entity:BankRule:');
    } catch (err) {
      const why = err instanceof Error && err.message ? ` ${err.message}` : '';
      toast.push(`The line is posted, but the rule was not saved.${why}`, 'error');
    }
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (difference !== 0 && !postTo) {
      setAccountError(true);
      return;
    }
    if (whole && remember && !saysText) {
      focusFirstInvalid(formRef.current);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('matchBankStatementLines', {
        statement_line_id: line.id,
        ledger_ids: picked.map((l) => l.ledger_id),
        ...(difference !== 0
          ? {
              difference_account_id: postTo,
              ...(note.trim() ? { difference_note: note.trim() } : {}),
            }
          : {}),
      });
      toast.push(
        difference === 0 ? 'Statement line matched' : `Matched, ${money(difference)} posted`,
        'success',
      );
      if (whole && remember) await saveRule();
      onSaved();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Could not match the line.');
      setBusy(false);
    }
  };

  return (
    <ErpStack as="form" tight id={formId} ref={formRef} noValidate onSubmit={(e) => void submit(e)}>
      {error && <Notice>{error}</Notice>}
      {(ledgerPeriod || open.length > 8) && (
        <Field label="Find a ledger line" dense>
          <TextInput
            type="search"
            autoComplete="off"
            placeholder="Journal number, description, reference or amount"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </Field>
      )}
      <fieldset className="m-0 min-w-0 border-0 p-0">
        <legend className={cn(chromeText.xs, 'mb-1 p-0 font-medium text-ink2')}>
          Ledger lines this statement line is
        </legend>
        {ledgerPeriod && recon.error ? (
          <Notice>
            Could not load ledger lines.{' '}
            <Btn type="button" size="xs" variant="quiet" onClick={recon.reload}>
              Retry
            </Btn>
          </Notice>
        ) : checking ? (
          <p role="status">Loading ledger lines…</p>
        ) : lines.length === 0 ? (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {available.length === 0 && !search.trim()
              ? 'Every ledger line of this account is matched. Post the whole amount below.'
              : 'No unmatched ledger line fits that search.'}
          </p>
        ) : (
          <ul className="m-0 max-h-72 list-none overflow-y-auto rounded-[var(--radius)] border border-edge p-0">
            {lines.map((l) => (
              <li key={l.ledger_id} className="border-b border-edge last:border-0">
                <label className="flex cursor-pointer items-start gap-2 px-2.5 py-1.5 hover:bg-panel2">
                  <input
                    type="checkbox"
                    className="erp-check mt-0.5 shrink-0 accent-[var(--eh)]"
                    checked={chosen.has(l.ledger_id)}
                    onChange={() => toggle(l)}
                  />
                  <span className={cn(chromeText.sm, 'min-w-0 flex-1')}>
                    <span className="block truncate text-ink">
                      {l.description || l.journal_number}
                    </span>
                    <span className={cn(chromeText.tight, 'block truncate text-ink3')}>
                      {[
                        dayMediumLabel(l.date.slice(0, 10)),
                        l.journal_number,
                        l.reference,
                        l.offset ? 'cancelled out' : '',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </span>
                  </span>
                  <span className={cn(chromeText.sm, 'erp-num shrink-0 text-ink')}>
                    {money(l.amount)}
                  </span>
                </label>
              </li>
            ))}
          </ul>
        )}
        {ledgerPager}
        {ledgerPeriod && picked.length > 0 && (
          <div className="mt-2 flex flex-wrap gap-2">
            {picked.map((entry) => (
              <Btn
                type="button"
                key={entry.ledger_id}
                size="xs"
                variant="quiet"
                onClick={() => toggle(entry)}
                aria-label={`Remove ${entry.journal_number} from match`}
              >
                {entry.journal_number} · {money(entry.amount)} ×
              </Btn>
            ))}
          </div>
        )}
      </fieldset>
      <dl
        className={cn(
          chromeText.sm,
          'm-0 grid grid-cols-[1fr_auto] gap-x-3 gap-y-0.5 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2',
        )}
        role="status"
      >
        <dt className="text-ink3">Statement line</dt>
        <dd className="erp-num m-0 text-end text-ink">{money(line.amount)}</dd>
        <dt className="text-ink3">{countOf(picked.length, 'chosen ledger line')}</dt>
        <dd className="erp-num m-0 text-end text-ink">{money(total)}</dd>
        <dt className="font-medium text-ink2">
          {picked.length === 0 ? 'To post' : 'Difference to post'}
        </dt>
        <dd className={cn('erp-num m-0 text-end', difference !== 0 && 'font-semibold text-warn')}>
          {money(difference)}
        </dd>
      </dl>
      {difference !== 0 && (
        <ErpGrid min="12rem" fit>
          <Field
            label={picked.length === 0 ? 'Post it to' : 'Post the difference to'}
            required
            error={accountError && !postTo ? 'Choose the account.' : undefined}
            hint={
              difference < 0 ? 'A bank fee, for example.' : 'Interest the bank paid, for example.'
            }
          >
            <PostToAccountSelect
              value={postTo}
              onChange={(id) => {
                setAccount(id);
                setAccountError(false);
              }}
            />
          </Field>
          <Field label="What it is for" hint="Optional. The bank’s own text is used otherwise.">
            <TextInput
              placeholder="Bank charges for the month"
              autoComplete="off"
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </Field>
        </ErpGrid>
      )}
      {whole && (
        <div className="flex flex-col gap-2">
          <label className={cn(chromeText.sm, 'flex cursor-pointer items-start gap-2 text-ink')}>
            <input
              type="checkbox"
              className="erp-check mt-0.5 shrink-0 accent-[var(--eh)]"
              checked={remember}
              onChange={(e) => setRemember(e.target.checked)}
            />
            Offer this account for lines like it next time
          </label>
          {remember && (
            <Field
              label="When the line says"
              required
              error={saysText ? undefined : 'Enter at least three letters of the bank’s text.'}
              hint="Leave out dates and numbers that change. Bank rules in the menu list what is remembered."
            >
              <TextInput
                placeholder="MONTHLY FEE"
                autoComplete="off"
                value={text}
                onChange={(e) => setText(e.target.value)}
              />
            </Field>
          )}
        </div>
      )}
    </ErpStack>
  );
}
