// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { OrgNode } from '../lib/orgChart';
import { OrgSearch } from './OrgSearch';

const node = (id: string, title = ''): OrgNode => ({
  id,
  kind: 'person',
  person: {
    id,
    name: id,
    title,
    departmentId: '',
    managerId: '',
    status: 'active',
    hireDate: null,
    email: '',
  },
  children: [],
});

const NODES = [node('Amira', 'Engineer'), node('Bassem'), node('Carla')];

function Harness({ onPick }: { readonly onPick: (node: OrgNode) => void }) {
  const [query, setQuery] = useState('');
  const results = query ? NODES.filter((n) => n.id.toLowerCase().includes(query)) : [];
  return (
    <OrgSearch
      label="Find a person"
      query={query}
      results={results}
      onQuery={setQuery}
      onPick={onPick}
    />
  );
}

afterEach(cleanup);

describe('OrgSearch', () => {
  it('announces itself as a combobox that owns its list of matches', () => {
    render(<Harness onPick={vi.fn()} />);
    const input = screen.getByRole('combobox', { name: 'Find a person' });
    expect(input.getAttribute('aria-expanded')).toBe('false');
    fireEvent.change(input, { target: { value: 'a' } });
    expect(input.getAttribute('aria-expanded')).toBe('true');
    const list = screen.getByRole('listbox', { name: 'Matches' });
    expect(input.getAttribute('aria-controls')).toBe(list.id);
    const options = screen.getAllByRole('option');
    expect(options).toHaveLength(3);
    expect(input.getAttribute('aria-activedescendant')).toBe(options[0]?.id);
  });

  it('moves through the matches with the arrows and takes the highlighted one on Enter', () => {
    const onPick = vi.fn();
    render(<Harness onPick={onPick} />);
    const input = screen.getByRole('combobox');
    fireEvent.change(input, { target: { value: 'a' } });
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    const options = screen.getAllByRole('option');
    expect(options[1]?.getAttribute('aria-selected')).toBe('true');
    expect(input.getAttribute('aria-activedescendant')).toBe(options[1]?.id);
    fireEvent.keyDown(input, { key: 'ArrowUp' });
    fireEvent.keyDown(input, { key: 'ArrowUp' });
    expect(options[2]?.getAttribute('aria-selected')).toBe('true');
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onPick).toHaveBeenCalledWith(NODES[2]);
    expect(screen.queryByRole('listbox')).toBeNull();
  });

  it('picks a match by click and clears on Escape', () => {
    const onPick = vi.fn();
    render(<Harness onPick={onPick} />);
    const input = screen.getByRole('combobox') as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'bass' } });
    fireEvent.click(screen.getByRole('option', { name: /Bassem/ }));
    expect(onPick).toHaveBeenCalledWith(NODES[1]);
    fireEvent.change(input, { target: { value: 'zz' } });
    expect(screen.getByRole('status').textContent).toBe('No one matches.');
    fireEvent.keyDown(input, { key: 'Escape' });
    expect(input.value).toBe('');
    expect(screen.queryByRole('status')).toBeNull();
  });
});
