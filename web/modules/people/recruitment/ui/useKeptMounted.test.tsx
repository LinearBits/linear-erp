// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { useKeptMounted } from './useKeptMounted';

afterEach(cleanup);

function Draft() {
  const [text, setText] = useState('');
  return <input aria-label="Draft" value={text} onChange={(e) => setText(e.target.value)} />;
}

function Harness() {
  const [open, setOpen] = useState(true);
  const tools = useKeptMounted(<Draft />);
  return (
    <>
      <button tabIndex={0} type="button" onClick={() => setOpen(!open)}>
        Toggle
      </button>
      {open && <aside aria-label="Inspector">{tools.slot}</aside>}
      {tools.kept}
    </>
  );
}

describe('useKeptMounted', () => {
  it('keeps what was typed while its slot is hidden and shown again', () => {
    render(<Harness />);
    fireEvent.change(screen.getByLabelText('Draft'), { target: { value: 'Strong on trade-offs' } });

    fireEvent.click(screen.getByRole('button', { name: 'Toggle' }));
    expect(screen.queryByRole('complementary', { name: 'Inspector' })).toBeNull();
    expect(screen.queryByLabelText('Draft')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Toggle' }));
    const inspector = screen.getByRole('complementary', { name: 'Inspector' });
    const draft = screen.getByLabelText<HTMLInputElement>('Draft');
    expect(inspector.contains(draft)).toBe(true);
    expect(draft.value).toBe('Strong on trade-offs');

    fireEvent.change(draft, { target: { value: 'Strong on trade-offs, weak on tests' } });
    expect(draft.value).toBe('Strong on trade-offs, weak on tests');
  });
});
