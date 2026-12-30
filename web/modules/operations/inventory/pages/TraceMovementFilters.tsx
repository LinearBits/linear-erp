import { useState } from 'react';
import { Btn, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { movementType } from '@erp/kit/supplyStock';

interface MovementFields {
  kind: string;
  warehouse: string;
  reference: string;
  party?: string;
}

export function useTraceMovementFilters<T>(
  movements: readonly T[],
  fields: (row: T) => MovementFields,
  placeholder: string,
) {
  const [query, setQuery] = useState('');
  const [kind, setKind] = useState('');
  const [warehouse, setWarehouse] = useState('');
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || kind || warehouse);
  const kinds = new Set<string>();
  const warehouses = new Set<string>();
  const rows = movements.filter((movement) => {
    const item = fields(movement);
    if (item.kind) kinds.add(item.kind);
    if (item.warehouse) warehouses.add(item.warehouse);
    return (
      (!kind || item.kind === kind) &&
      (!warehouse || item.warehouse === warehouse) &&
      (!term ||
        item.reference.toLowerCase().includes(term) ||
        item.party?.toLowerCase().includes(term))
    );
  });
  const clear = () => {
    setQuery('');
    setKind('');
    setWarehouse('');
  };
  const controls = (movements.length > 0 || filtered) && (
    <div className="flex flex-wrap items-center gap-2 px-3 py-2">
      <SearchField
        label="Search movements"
        placeholder={placeholder}
        value={query}
        onChange={setQuery}
        onClear={() => setQuery('')}
        className="w-48 max-w-full"
      />
      <select
        aria-label="Movement type"
        className={cn(INPUT_CLS, 'w-auto max-w-full')}
        value={kind}
        onChange={(e) => setKind(e.target.value)}
      >
        <option value="">All movements</option>
        {[...kinds].map((value) => (
          <option key={value} value={value}>
            {movementType(value).label}
          </option>
        ))}
      </select>
      {(warehouses.size > 1 || warehouse) && (
        <select
          aria-label="Movement warehouse"
          className={cn(INPUT_CLS, 'w-auto max-w-full')}
          value={warehouse}
          onChange={(e) => setWarehouse(e.target.value)}
        >
          <option value="">All warehouses</option>
          {[...warehouses].map((value) => (
            <option key={value} value={value}>
              {value}
            </option>
          ))}
        </select>
      )}
      {filtered && (
        <Btn variant="quiet" onClick={clear}>
          Clear filters
        </Btn>
      )}
    </div>
  );
  return { rows, controls, filtered, clear };
}
