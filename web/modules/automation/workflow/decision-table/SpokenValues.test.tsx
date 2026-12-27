// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { unlistedField, type RuleField } from '../lib/ruleFields';
import { SpokenChanges } from './SpokenValues';

const FIELDS: Readonly<Record<string, RuleField>> = {
  base_price: { path: 'base_price', label: 'Price so far', kind: 'number' },
  allowed: { path: 'allowed', label: 'Allowed', kind: 'yes_no' },
};
const nameOf = (path: string) => FIELDS[path] ?? unlistedField(path);
const lines = () => screen.getAllByRole('listitem').map((item) => item.textContent);

afterEach(cleanup);

describe('what a step changed', () => {
  it('reads as the value before and after, with as many decimals, what changed before what is new', () => {
    render(
      <SpokenChanges
        label="What it changed"
        nameOf={nameOf}
        changes={[
          { field: 'price_source', after: 'price_list' },
          { field: 'base_price', before: 10, after: 8.5 },
          { field: 'allowed', before: true, after: false },
          { field: 'quantity', before: 2, after: 3 },
        ]}
      />,
    );
    expect(lines()).toEqual([
      'Price so far: 10.00 →is now 8.50',
      'Allowed: Yes →is now No',
      'Quantity: 2 →is now 3',
      'Price source: “price_list”',
    ]);
  });

  it('shows the first few of many, and the rest when somebody asks', () => {
    const changes = Array.from({ length: 8 }, (_, index) => ({ field: `f${index}`, after: index }));
    render(<SpokenChanges label="What it changed" nameOf={nameOf} changes={changes} />);
    expect(lines()).toHaveLength(4);
    fireEvent.click(screen.getByRole('button', { name: 'Show 4 more values' }));
    expect(lines()).toHaveLength(8);
    expect(screen.queryByRole('button')).toBeNull();
  });
});
