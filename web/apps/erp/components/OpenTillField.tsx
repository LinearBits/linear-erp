import { useEffect, useRef } from 'react';
import { Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '../hooks/useErpSession';
import { LoadFailed } from './CommerceBlocks';

export interface OpenTill {
  readonly sessionId: string;
  readonly registerId: string;
}

/** Which open drawer cash goes into or comes out of. The only open one is chosen by itself. */
export function OpenTillField({
  label,
  value,
  error,
  instead = 'card or bank transfer',
  disabled = false,
  onChange,
}: {
  readonly label: string;
  readonly value: OpenTill | null;
  readonly error?: string | undefined;
  /** What to choose when no till can be. */
  readonly instead?: string | undefined;
  readonly disabled?: boolean | undefined;
  readonly onChange: (till: OpenTill | null) => void;
}) {
  const allowed = useErpCan()('cashier_sessions:view');
  const tills = useErpResource(allowed ? 'entity:CashierSession:open-tills' : null, (signal) =>
    listEntities('CashierSession', {
      filter: { status: 'open' },
      sort: '-opened_at',
      size: 50,
      fields: ['id', 'register_id', 'session_number', 'register_name', 'cashier_name'],
      signal,
    }),
  );
  const items = tills.data?.items;
  const tillOf = (id: string): OpenTill | null => {
    const row = items?.find((item) => item.id === id);
    return row ? { sessionId: id, registerId: String(row['register_id'] ?? '') } : null;
  };
  const chose = useRef(false);
  const only = items?.length === 1 ? String(items[0]?.id ?? '') : '';
  useEffect(() => {
    if (!only || chose.current) return;
    chose.current = true;
    onChange(tillOf(only));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, when the list arrives
  }, [only]);
  const none =
    items?.length === 0
      ? `No till is open. Open one under Point of sale, or choose ${instead}.`
      : undefined;

  return (
    <>
      <Field
        label={label}
        required
        error={error && (none ?? error)}
        hint={
          !allowed
            ? `You cannot see open tills. Ask someone who can, or choose ${instead}.`
            : (none ?? 'It is counted when that till closes.')
        }
      >
        <select
          className={INPUT_CLS}
          value={value?.sessionId ?? ''}
          disabled={!allowed || disabled}
          onChange={(e) => onChange(tillOf(e.target.value))}
        >
          <option value="">{tills.loading ? 'Loading open tills…' : 'Choose a till'}</option>
          {items?.map((item) => (
            <option key={String(item.id)} value={String(item.id)}>
              {[item['register_name'], item['session_number'], item['cashier_name']]
                .filter((part) => typeof part === 'string' && part)
                .join(' · ')}
            </option>
          ))}
        </select>
      </Field>
      {(tills.error ?? tills.lastError) && (
        <LoadFailed
          quiet
          what="open tills"
          error={tills.error ?? tills.lastError}
          onRetry={tills.reload}
        />
      )}
    </>
  );
}
