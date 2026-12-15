// @vitest-environment happy-dom
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Mention } from '../lib/mentions';

const people = [
  { id: 'me', name: 'Amira Hassan', email: 'amira@example.com' },
  { id: 'u2', name: 'Omar Said', email: 'omar@example.com' },
  { id: 'u3', name: 'Nadia Farouk', email: '' },
];
const lookups: string[] = [];
const fetches: Promise<unknown>[] = [];

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) {
      lookups.push(key);
      fetches.push(load(new AbortController().signal));
    }
    return key
      ? { data: people, loading: false, error: null }
      : { data: undefined, loading: false, error: null };
  },
}));
const callErpFunction = vi.fn(async () => ({ items: [] }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...(args as [])),
}));

import { MentionTextArea } from './MentionTextArea';

let picked: Mention[] = [];
const outerKeys = vi.fn();

function Composer({ enabled = true }: { readonly enabled?: boolean }) {
  const [value, setValue] = useState('');
  const [mentions, setMentions] = useState<Mention[]>([]);
  return (
    <div onKeyDown={outerKeys}>
      <MentionTextArea
        aria-label="Write a comment"
        value={value}
        onValueChange={setValue}
        mentions={mentions}
        onMentionsChange={(next) => {
          picked = next;
          setMentions(next);
        }}
        enabled={enabled}
        excludeUserId="me"
      />
    </div>
  );
}

const box = () => screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Write a comment' });

function type(value: string) {
  fireEvent.change(box(), { target: { value } });
  act(() => vi.advanceTimersByTime(200));
}

beforeEach(() => vi.useFakeTimers());

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  picked = [];
  lookups.length = 0;
  fetches.length = 0;
  callErpFunction.mockClear();
  outerKeys.mockClear();
});

describe('MentionTextArea', () => {
  it('suggests the company’s members after @, without the writer', async () => {
    render(<Composer />);
    type('Thanks @om');
    expect(lookups.at(-1)).toBe('collaboration:mention-members:om');
    await Promise.all(fetches);
    // One more than it shows: the writer may be among them.
    expect(callErpFunction).toHaveBeenLastCalledWith(
      'listMentionableMembers',
      { q: 'om', limit: 9 },
      expect.any(AbortSignal),
    );
    const list = screen.getByRole('listbox', { name: 'People to mention' });
    const options = within(list).getAllByRole('option');
    // An email shows only when the lookup returns one (the viewer may read people).
    expect(options.map((o) => o.textContent)).toEqual([
      'Omar Saidomar@example.com',
      'Nadia Farouk',
    ]);
    expect(box().getAttribute('aria-autocomplete')).toBe('list');
    expect(box().getAttribute('aria-activedescendant')).toBe(options[0]?.id);
  });

  it('moves through the list with the arrow keys and picks with Enter', () => {
    render(<Composer />);
    type('Thanks @');
    fireEvent.keyDown(box(), { key: 'ArrowDown' });
    const options = screen.getAllByRole('option');
    expect(options[1]?.getAttribute('aria-selected')).toBe('true');
    expect(box().getAttribute('aria-activedescendant')).toBe(options[1]?.id);
    fireEvent.keyDown(box(), { key: 'ArrowUp' });
    fireEvent.keyDown(box(), { key: 'ArrowDown' });
    fireEvent.keyDown(box(), { key: 'Enter' });
    expect(box().value).toBe('Thanks @Nadia Farouk ');
    expect(picked).toEqual([{ user_id: 'u3', name: 'Nadia Farouk' }]);
    expect(screen.queryByRole('listbox')).toBeNull();
  });

  it('picks with a click and keeps earlier mentions still in the text', () => {
    render(<Composer />);
    type('@');
    fireEvent.click(screen.getByRole('option', { name: /Omar Said/ }));
    expect(box().value).toBe('@Omar Said ');
    type(`${box().value}and @na`);
    fireEvent.click(screen.getByRole('option', { name: /Nadia Farouk/ }));
    expect(box().value).toBe('@Omar Said and @Nadia Farouk ');
    expect(picked).toEqual([
      { user_id: 'u2', name: 'Omar Said' },
      { user_id: 'u3', name: 'Nadia Farouk' },
    ]);
  });

  it('closes the list on Escape without the key reaching the sheet behind it', () => {
    render(<Composer />);
    type('Hi @o');
    fireEvent.keyDown(box(), { key: 'Escape' });
    expect(screen.queryByRole('listbox')).toBeNull();
    expect(outerKeys).not.toHaveBeenCalled();
    fireEvent.keyDown(box(), { key: 'Escape' });
    expect(outerKeys).toHaveBeenCalledTimes(1);
  });

  it('says when nobody matches', () => {
    people.splice(1, 2);
    try {
      render(<Composer />);
      type('@zz');
      expect(screen.getByRole('status').textContent).toBe('No one matches “zz”.');
    } finally {
      people.splice(
        1,
        0,
        { id: 'u2', name: 'Omar Said', email: 'omar@example.com' },
        { id: 'u3', name: 'Nadia Farouk', email: '' },
      );
    }
  });

  it('is a plain text box without the right to post comments', () => {
    render(<Composer enabled={false} />);
    type('Hi @om');
    expect(screen.queryByRole('listbox')).toBeNull();
    expect(lookups).toEqual([]);
    expect(box().getAttribute('aria-autocomplete')).toBeNull();
  });
});
