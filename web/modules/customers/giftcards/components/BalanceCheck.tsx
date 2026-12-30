import { useId, useState, type FormEvent } from 'react';
import { CreditCardIcon, SearchIcon } from 'lucide-react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';
import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { BalanceBar } from './BalanceBar';
import { cardStatus, effectiveCardStatus, formatDay } from '../lib/giftCards';
import { useBalanceCheck } from '../lib/giftCardsApi';

/** Numbers every check, so none is answered from an earlier one (even after a remount). */
const BALANCE_ATTEMPT_TOKEN = createRuntimeToken<{ last: number }>('erp:giftcard-balance-attempt');

/**
 * Reads a card's standing by its number, with a way to open the card. A card
 * write elsewhere on the page re-reads it, so a failure is a quiet status that
 * never takes focus.
 */
export function BalanceCheck({
  currency,
  onOpen,
}: {
  readonly currency: string | undefined;
  readonly onOpen: (cardId: string) => void;
}) {
  const runtime = useAppRuntime();
  const hintId = useId();
  const errorId = useId();
  const [code, setCode] = useState('');
  const [checked, setChecked] = useState({ code: '', attempt: 0 });
  const check = useBalanceCheck(checked.code, checked.attempt);
  const busy = check.loading;
  const error = checked.code ? check.error : null;
  const result = checked.code && !error ? (check.data ?? null) : null;

  const submit = (event: FormEvent) => {
    event.preventDefault();
    // Card numbers are stored upper-case; a typed `gc-7` is the same card.
    const number = code.trim().toUpperCase();
    if (!number || busy) return;
    const attempts = runtime.get(BALANCE_ATTEMPT_TOKEN, (rt) => {
      const state = { last: 0 };
      rt.onAccountReset(() => {
        state.last = 0;
      });
      return state;
    });
    attempts.last += 1;
    setChecked({ code: number, attempt: attempts.last });
  };

  const money = (value: number) => formatMoney(value, result?.currency || currency);

  return (
    <ErpStack as="form" tight onSubmit={submit} className="p-[var(--erp-panel-pad,0.75rem)]">
      <div className="flex gap-[var(--erp-gap,0.5rem)]">
        <TextInput
          aria-label="Card number"
          aria-describedby={error ? errorId : !result && !busy ? hintId : undefined}
          aria-invalid={error ? true : undefined}
          placeholder="Card number"
          value={code}
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          enterKeyHint="search"
          onChange={(e) => {
            setCode(e.target.value);
            setChecked({ code: '', attempt: 0 });
          }}
          className="font-mono"
        />
        <Btn
          type="submit"
          variant="ghost"
          icon={<SearchIcon className="size-3.5" />}
          loading={busy}
          disabled={!code.trim()}
        >
          Check
        </Btn>
      </div>
      {!result && !error && !busy && (
        <p id={hintId} className={cn(chromeText.xs, 'text-ink3')}>
          Type or scan a card number to see what is left on it, its status, and when it expires.
        </p>
      )}
      {error && (
        <ErpFormError id={errorId} quiet>
          {error}
        </ErpFormError>
      )}
      <div aria-live="polite">
        {result && (
          <div className="erp-hero flex flex-col gap-2 rounded-[var(--radius)] border px-3 py-2.5">
            <div className="flex items-center gap-[var(--erp-gap,0.5rem)]">
              <span aria-hidden="true" className="erp-chip erp-chip--solid size-9">
                <CreditCardIcon className="size-4" />
              </span>
              <div className="min-w-0 flex-1">
                <p className={cn(chromeText.xs, 'truncate font-mono text-ink3')}>
                  {result.cardNumber}
                </p>
                <p className="text-xl font-semibold tabular-nums text-ink">
                  {money(result.balance)}
                </p>
              </div>
              <StatusChip
                option={cardStatus(
                  effectiveCardStatus({ status: result.status, expires_at: result.expiresAt }),
                )}
              />
            </div>
            <BalanceBar balance={result.balance} initial={result.initial} />
            <div className="flex items-center justify-between gap-2">
              <p className={cn(chromeText.xs, 'min-w-0 text-ink3')}>
                {`of ${money(result.initial)} · ${result.expiresAt ? `expires ${formatDay(result.expiresAt)}` : 'never expires'}`}
              </p>
              {result.id && (
                <Btn size="xs" variant="ghost" onClick={() => onOpen(result.id)}>
                  Open card
                </Btn>
              )}
            </div>
          </div>
        )}
      </div>
    </ErpStack>
  );
}
