import { useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { dayMediumLabel, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { SearchField } from '@erp/components/HubParts';
import { text } from '../lib/values';

export function RunEmployeeSelection({
  people,
  selected,
  onSelect,
  disabled,
  final,
}: {
  readonly people: readonly ErpRecord[];
  readonly selected: ReadonlySet<string>;
  readonly onSelect: (next: ReadonlySet<string>) => void;
  readonly disabled: boolean;
  readonly final: boolean;
}) {
  const [query, setQuery] = useState('');
  const matches = matchTerms(query);
  const visible = people.filter((person) => matches(text(person['full_name'])));
  const selectShown = () => onSelect(new Set([...selected, ...visible.map((p) => String(p.id))]));
  return (
    <fieldset className="flex flex-col gap-2 border-0 p-0" disabled={disabled}>
      <legend className={cn(chromeText.xs, 'pb-1 font-medium text-ink2')}>Who is paid now</legend>
      <div className="flex flex-wrap items-center gap-2">
        <SearchField
          label="Search employees"
          placeholder="Employee name"
          value={query}
          onChange={setQuery}
          onClear={() => setQuery('')}
          className="w-full max-w-xs"
        />
        <Btn
          type="button"
          size="sm"
          variant="quiet"
          disabled={!visible.length}
          onClick={selectShown}
        >
          Select shown
        </Btn>
        <Btn
          type="button"
          size="sm"
          variant="quiet"
          disabled={!selected.size}
          onClick={() => onSelect(new Set())}
        >
          Clear selection
        </Btn>
        <span role="status" className={cn(chromeText.sm, 'text-ink2')}>
          {countOf(selected.size, 'employee')} selected
        </span>
      </div>
      <div className="flex max-h-64 flex-col gap-1 overflow-y-auto">
        {visible.map((person) => {
          const id = String(person.id);
          const lastDay = isoDayOf(person['termination_date']);
          return (
            <label key={id} className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}>
              <input
                className="erp-check accent-[var(--eh)]"
                type="checkbox"
                checked={selected.has(id)}
                onChange={() => {
                  const next = new Set(selected);
                  if (!next.delete(id)) next.add(id);
                  onSelect(next);
                }}
              />
              <span>{text(person['full_name']) || 'Employee'}</span>
              {final && lastDay && (
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  Last day {dayMediumLabel(lastDay)}
                </span>
              )}
            </label>
          );
        })}
      </div>
      {!visible.length && (
        <p className={cn(chromeText.sm, 'text-ink3')}>No employees match this search.</p>
      )}
    </fieldset>
  );
}
