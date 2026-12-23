import { useId, useMemo, useState, type FormEvent } from 'react';
import { PlusIcon, SplitIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { pairKey, pairLabel, type PairList, type PermissionPair as PairRow } from '../lib/duties';
import { errorText } from '../lib/format';
import { actionLabel, EDITABLE_ACTIONS, permissionAreas } from '../lib/permissionAreas';

export const PAIRS_KEY = 'access:duties:pairs';

function refreshPairs(): void {
  invalidateErpResources('access:duties:');
}

function PermissionPicker({
  label,
  value,
  onChange,
}: {
  readonly label: string;
  readonly value: string;
  readonly onChange: (value: string) => void;
}) {
  const areas = useMemo(() => permissionAreas(), []);
  const [area = '', action = ''] = value.split(':');
  return (
    <fieldset className="grid gap-2 sm:grid-cols-[2fr_1fr]">
      <legend className={cn(chromeText.xs, 'mb-1 font-medium text-ink2')}>{label}</legend>
      <select
        aria-label={`${label}: area`}
        className={cn(INPUT_CLS, 'erp-select')}
        value={area}
        onChange={(e) => onChange(`${e.target.value}:${action || 'create'}`)}
      >
        <option value="">Choose an area</option>
        {areas.map((a) => (
          <option key={a.value} value={a.value}>
            {a.label}
          </option>
        ))}
      </select>
      <select
        aria-label={`${label}: action`}
        className={cn(INPUT_CLS, 'erp-select')}
        value={action || 'create'}
        disabled={!area}
        onChange={(e) => onChange(`${area}:${e.target.value}`)}
      >
        {EDITABLE_ACTIONS.map((a) => (
          <option key={a} value={a}>
            {actionLabel(a)}
          </option>
        ))}
      </select>
    </fieldset>
  );
}

function AddPair({ onDone }: { readonly onDone: () => void }) {
  const toast = useToast();
  const formId = useId();
  const [first, setFirst] = useState('');
  const [second, setSecond] = useState('');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!first.split(':')[0] || !second.split(':')[0]) {
      setError('Choose an area for both permissions.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('savePermissionPair', { first, second, mode: 'warn', reason });
      refreshPairs();
      toast.push('The pair is on the list', 'success');
      onDone();
    } catch (err) {
      setError(errorText(err, 'Could not add the pair.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      id={formId}
      aria-label="Add a pair"
      onSubmit={(e) => void save(e)}
      className="flex flex-col gap-3 border-b border-edge p-[var(--erp-panel-pad,0.75rem)]"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="grid gap-3 lg:grid-cols-2">
        <PermissionPicker label="Nobody should both" value={first} onChange={setFirst} />
        <PermissionPicker label="and" value={second} onChange={setSecond} />
      </div>
      <Field label="Why" hint="Shown with the warning. You can leave it empty.">
        <TextInput
          value={reason}
          maxLength={200}
          autoComplete="off"
          placeholder="Could give away stock."
          onChange={(e) => setReason(e.target.value)}
        />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Btn type="submit" variant="primary" size="sm" loading={busy}>
          Add the pair
        </Btn>
        <Btn variant="ghost" size="sm" disabled={busy} onClick={onDone}>
          Cancel
        </Btn>
      </div>
    </form>
  );
}

/** The permissions the company keeps apart, with those it switched off. */
export function PermissionPairs() {
  const toast = useToast();
  const list = useErpResource(PAIRS_KEY, (signal) =>
    callErpFunction<PairList | null>('listPermissionPairs', undefined, signal),
  );
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState('');
  const canChange = list.data?.can_change ?? false;
  const pairs = list.data?.pairs ?? [];

  const change = async (pair: PairRow, fn: string, body: object, done: string) => {
    setBusy(pairKey(pair));
    try {
      await callErpFunction(fn, { first: pair.first, second: pair.second, ...body });
      refreshPairs();
      toast.push(done, 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not change the list.'), 'error');
    } finally {
      setBusy('');
    }
  };

  return (
    <ErpSection
      title="Kept apart"
      icon={SplitIcon}
      description="Two things one person should not do alone. Giving somebody both only warns; nothing is blocked."
      landmark
      actions={
        canChange && !adding ? (
          <Btn
            size="sm"
            variant="quiet"
            icon={<PlusIcon className="size-3.5" />}
            onClick={() => setAdding(true)}
          >
            Add a pair
          </Btn>
        ) : undefined
      }
    >
      {adding && <AddPair onDone={() => setAdding(false)} />}
      {list.error && !list.data ? (
        <LoadFailed title="The list could not load" error={list.error} onRetry={list.reload} />
      ) : !list.data ? (
        <div role="status" aria-label="Loading the list" className="flex flex-col gap-2 p-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      ) : (
        <ul aria-label="Permissions kept apart" className="divide-y divide-edge">
          {pairs.map((pair) => {
            const off = pair.mode === 'off';
            const name = pairLabel(pair);
            const waiting = busy === pairKey(pair);
            return (
              <li
                key={pairKey(pair)}
                className="flex flex-wrap items-center gap-x-3 gap-y-2 px-[var(--erp-panel-pad,0.75rem)] py-2.5"
              >
                <span className="min-w-[14rem] flex-1">
                  <span
                    className={cn(
                      chromeText.sm,
                      'block font-medium',
                      off ? 'text-ink3' : 'text-ink',
                    )}
                  >
                    {name}
                  </span>
                  {pair.reason && (
                    <span className={cn(chromeText.xs, 'block text-ink3')}>{pair.reason}</span>
                  )}
                </span>
                <Chip tone={off ? 'muted' : 'warn'} icon={null}>
                  {off ? 'Off' : 'Warns'}
                </Chip>
                {canChange && (
                  <span className="flex gap-1.5">
                    <Btn
                      size="xs"
                      variant="quiet"
                      loading={waiting}
                      aria-label={`${off ? 'Warn about' : 'Switch off'} ${name}`}
                      onClick={() =>
                        void change(
                          pair,
                          'savePermissionPair',
                          { mode: off ? 'warn' : 'off', reason: pair.reason },
                          off ? 'The pair warns again' : 'The pair is switched off',
                        )
                      }
                    >
                      {off ? 'Switch on' : 'Switch off'}
                    </Btn>
                    {!pair.starting && (
                      <Btn
                        size="xs"
                        variant="danger"
                        disabled={waiting}
                        aria-label={`Remove ${name}`}
                        onClick={() =>
                          void change(pair, 'removePermissionPair', {}, 'The pair is removed')
                        }
                      >
                        Remove
                      </Btn>
                    )}
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {list.data && !canChange && (
        <p className={cn(chromeText.xs, 'border-t border-edge p-3 text-ink3')}>
          An administrator of the company changes this list.
        </p>
      )}
    </ErpSection>
  );
}
