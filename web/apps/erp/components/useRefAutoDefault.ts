import { useEffect, useEffectEvent, useRef } from 'react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import type { ErpRecord, ErpRefAutoSelect } from '@erp/kit/entity';
import { refSource } from '@erp/kit/refSources';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

const AUTO_CANDIDATE_LIMIT = 10;

function isCandidateActive(record: ErpRecord): boolean {
  if (record['is_active'] === false || record['archived'] === true) return false;
  const status = typeof record['status'] === 'string' ? record['status'].toLowerCase() : '';
  if (
    status === 'archived' ||
    status === 'inactive' ||
    status === 'closed' ||
    status === 'cancelled' ||
    status === 'terminated'
  ) {
    return false;
  }
  return typeof record.id === 'string' && record.id.trim() !== '';
}

export function pickAutoDefaultRecord(
  items: readonly ErpRecord[],
  mode: ErpRefAutoSelect,
): ErpRecord | undefined {
  const active = items.filter(isCandidateActive);
  if (active.length === 0) return undefined;
  if (mode === 'default') {
    const preferred = active.find(
      (r) => r['is_default'] === true || r['is_base'] === true || r['warehouse_type'] === 'main',
    );
    if (preferred) return preferred;
  }
  return active.length === 1 ? active[0] : undefined;
}

/**
 * Resolves and applies a default or sole active record for a `RefPicker` on create
 * forms without overriding an existing selection or re-applying after a user clears it.
 */
export function useRefAutoDefault({
  entity,
  filter,
  value,
  autoSelect,
  onChange,
}: {
  readonly entity: string;
  readonly filter?: Readonly<Record<string, string | number | boolean>> | undefined;
  readonly value: string;
  readonly autoSelect?: ErpRefAutoSelect | undefined;
  readonly onChange: (id: string) => void;
}): { readonly markUserCleared: () => void } {
  const runtime = useAppRuntime();
  const clearedRef = useRef(false);
  const appliedRef = useRef(false);
  const filterKey = filter ? JSON.stringify(filter) : '';
  const source = refSource(entity, runtime);
  const enabled = Boolean(autoSelect) && value === '' && !clearedRef.current && !appliedRef.current;

  const candidates = useErpResource(
    enabled ? `entity:${entity}:autodefault:${filterKey}` : null,
    async (signal) =>
      source
        ? { items: await source.search('', AUTO_CANDIDATE_LIMIT, signal) }
        : listEntities(entity, {
            size: AUTO_CANDIDATE_LIMIT,
            countMode: 'pending',
            ...(filter ? { filter } : {}),
            signal,
          }),
  );

  const applySelection = useEffectEvent((id: string) => {
    appliedRef.current = true;
    onChange(id);
  });

  useEffect(() => {
    if (!autoSelect || value !== '' || clearedRef.current || appliedRef.current) return;
    const items = candidates.data?.items;
    if (!items) return;
    const chosen = pickAutoDefaultRecord(items, autoSelect);
    if (chosen && typeof chosen.id === 'string') {
      applySelection(chosen.id);
    }
  }, [autoSelect, candidates.data, value]);

  return {
    markUserCleared: () => {
      clearedRef.current = true;
    },
  };
}
