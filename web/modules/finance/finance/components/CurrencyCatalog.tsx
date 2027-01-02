import { useRef, useState, type FormEvent } from 'react';
import { PencilIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  SkeletonText,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { createEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { decimalPlacesOf } from '../lib/fxRates';

/** A currency being added (no `id`) or edited. */
export interface CurrencyDraft {
  readonly id?: string | undefined;
  readonly updatedAt?: string | undefined;
  readonly code: string;
  readonly name: string;
  readonly symbol: string;
  readonly decimalPlaces: string;
  readonly isActive: boolean;
}

export const NEW_CURRENCY: CurrencyDraft = {
  code: '',
  name: '',
  symbol: '',
  decimalPlaces: '2',
  isActive: true,
};

function draftOf(row: ErpRecord, code: string, active: boolean): CurrencyDraft {
  return {
    id: String(row.id),
    updatedAt: typeof row.updated_at === 'string' ? row.updated_at : undefined,
    code,
    name: String(row['name'] ?? ''),
    symbol: String(row['symbol'] ?? ''),
    decimalPlaces: String(row['decimal_places'] ?? 2),
    isActive: active,
  };
}

/** The workspace's currencies, each editable unless it is sample data. */
export function CurrencyCatalogList({
  items,
  loading,
  error,
  onRetry,
  canEdit,
  onEdit,
}: {
  readonly items: readonly ErpRecord[];
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly canEdit: boolean;
  readonly onEdit: (draft: CurrencyDraft) => void;
}) {
  if (error && items.length === 0) {
    return (
      <LoadFailed bare title="Could not load the currencies" error={error} onRetry={onRetry} />
    );
  }
  if (items.length === 0) {
    return loading ? (
      <div role="status" aria-label="Loading the currencies">
        <SkeletonText lines={3} />
      </div>
    ) : (
      <p className={cn(chromeText.xs, 'text-ink3')}>No custom currencies added yet.</p>
    );
  }
  return (
    <ul className="m-0 list-none divide-y divide-edge p-0">
      {items.map((row) => {
        const code = String(row['code'] ?? '').toUpperCase();
        const active = row['is_active'] !== false;
        const isSample = row['is_sample'] === true;
        return (
          <li
            key={String(row.id)}
            className={cn(chromeText.sm, 'flex items-center justify-between gap-2 py-2')}
          >
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="font-mono font-semibold text-ink">{code}</span>
                {Boolean(row['symbol']) && (
                  <span className={cn(chromeText.xs, 'text-ink3')}>({String(row['symbol'])})</span>
                )}
                <span className={cn(chromeText.xs, 'truncate text-ink2')}>
                  {String(row['name'] ?? '')}
                </span>
              </div>
              <div className={cn(chromeText.xs, 'text-ink3')}>
                {countOf(Number(row['decimal_places'] ?? 2), 'decimal')}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              <Chip tone={active ? 'good' : 'muted'} icon={null}>
                {active ? 'Active' : 'Inactive'}
              </Chip>
              {canEdit && !isSample && (
                <Btn
                  size="xs"
                  variant="ghost"
                  icon={<PencilIcon className="size-3" />}
                  aria-label={`Edit ${code}`}
                  onClick={() => onEdit(draftOf(row, code, active))}
                >
                  Edit
                </Btn>
              )}
            </div>
          </li>
        );
      })}
    </ul>
  );
}

function sameDraft(a: CurrencyDraft, b: CurrencyDraft): boolean {
  return (
    a.code.trim() === b.code.trim() &&
    a.name.trim() === b.name.trim() &&
    a.symbol.trim() === b.symbol.trim() &&
    a.decimalPlaces.trim() === b.decimalPlaces.trim() &&
    a.isActive === b.isActive
  );
}

/**
 * Adds a currency or edits one (`Currency` records). `initial` is what the
 * form opened with; closing with other values asks first.
 */
export function CurrencyFormSheet({
  draft,
  initial,
  onChange,
  onClose,
  onSaved,
}: {
  readonly draft: CurrencyDraft | null;
  readonly initial: CurrencyDraft | null;
  readonly onChange: (draft: CurrencyDraft) => void;
  readonly onClose: () => void;
  readonly onSaved: () => void;
}) {
  const toast = useToast();
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const dirty = draft !== null && initial !== null && !sameDraft(draft, initial);
  const { guard, prompt } = useUnsavedChanges(dirty);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!draft || submitting.current) return;
    const code = draft.code.trim().toUpperCase();
    const name = draft.name.trim();
    if (!code || !name) return;
    const decimal_places = decimalPlacesOf(draft.decimalPlaces);
    submitting.current = true;
    setSaving(true);
    try {
      const payload = {
        code,
        name,
        symbol: draft.symbol.trim() || code,
        decimal_places,
        is_active: draft.isActive,
      };
      if (draft.id) {
        await updateEntity('Currency', draft.id, payload, draft.updatedAt);
        toast.push(`Updated ${code}`, 'success');
      } else {
        await createEntity('Currency', payload);
        toast.push(`Added ${code}`, 'success');
      }
      invalidateErpResources('entity:Currency:');
      onSaved();
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not save currency.', 'error');
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  return (
    <>
      <Sheet
        size="lg"
        open={draft !== null}
        busy={saving}
        onClose={() => {
          if (!saving) guard(onClose);
        }}
        title={draft?.id ? `Edit currency ${draft.code}` : 'Add currency'}
      >
        {draft && (
          <ErpStack as="form" tight onSubmit={(e) => void save(e)}>
            <Field label="ISO code" dense required>
              <TextInput
                value={draft.code}
                maxLength={6}
                autoComplete="off"
                placeholder="USD"
                onChange={(e) => onChange({ ...draft, code: e.target.value.toUpperCase() })}
                required
              />
            </Field>
            <Field label="Name" dense required>
              <TextInput
                value={draft.name}
                placeholder="US Dollar"
                onChange={(e) => onChange({ ...draft, name: e.target.value })}
                required
              />
            </Field>
            <ErpGrid min="9rem" fit>
              <Field label="Symbol" dense>
                <TextInput
                  value={draft.symbol}
                  placeholder="$"
                  onChange={(e) => onChange({ ...draft, symbol: e.target.value })}
                />
              </Field>
              <Field label="Decimal places" dense>
                <TextInput
                  type="number"
                  inputMode="numeric"
                  min="0"
                  max="6"
                  value={draft.decimalPlaces}
                  onChange={(e) => onChange({ ...draft, decimalPlaces: e.target.value })}
                />
              </Field>
            </ErpGrid>
            <ErpSwitch
              checked={draft.isActive}
              onChange={(isActive) => onChange({ ...draft, isActive })}
              label="Active for transactions & exchange rates"
            />
            <div className="flex justify-end gap-2 pt-2">
              <Btn
                type="button"
                variant="ghost"
                disabled={saving}
                onClick={() => {
                  if (!saving) guard(onClose);
                }}
              >
                Cancel
              </Btn>
              <Btn
                type="submit"
                variant="primary"
                disabled={saving || !draft.code.trim() || !draft.name.trim()}
                loading={saving}
              >
                {saving ? 'Saving…' : 'Save currency'}
              </Btn>
            </div>
          </ErpStack>
        )}
      </Sheet>
      {prompt}
    </>
  );
}
