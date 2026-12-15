// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { HistoryPanel, PinsPanel } from './IdPanels';
import type { HistoryEntry, Pin } from './sidebar-tools';

const HISTORY: HistoryEntry[] = [
  { id: 'a', uuid: '0190f0e2-7c1a-7b3e-9a41-5d2c6e8f1a2b', version: 'v7', at: 1_720_000_000_000 },
];

const PINS: Pin[] = [
  { id: 'a', label: 'Order', uuid: '0190f0e2-7c1a-7b3e-9a41-5d2c6e8f1a2b' },
  { id: 'b', label: 'Invoice', uuid: '0190f0e2-7c1a-7b3e-9a41-5d2c6e8f1a2c' },
];

function Pins() {
  const [pins, setPins] = useState(PINS);
  return (
    <PinsPanel
      current={PINS[0]?.uuid ?? ''}
      label=""
      onLabelChange={() => undefined}
      onAdd={() => undefined}
      pins={pins}
      onRemove={(id) => setPins((list) => list.filter((entry) => entry.id !== id))}
      onAdopt={() => undefined}
      copied={null}
      onCopy={() => undefined}
      onClose={() => undefined}
    />
  );
}

function History() {
  const [history, setHistory] = useState(HISTORY);
  return (
    <HistoryPanel
      history={history}
      onClear={() => setHistory([])}
      onAdopt={() => undefined}
      copied={null}
      onCopy={() => undefined}
      onClose={() => undefined}
    />
  );
}

describe('HistoryPanel', () => {
  afterEach(cleanup);

  it('keeps focus in the panel after clearing, when the Clear button turns disabled', async () => {
    render(<History />);
    const clear = screen.getByRole('button', { name: 'Clear' });
    clear.focus();
    fireEvent.click(clear);
    fireEvent.click(await screen.findByRole('button', { name: 'Clear history' }));

    expect(screen.getByText(/Nothing minted yet/)).toBeTruthy();
    expect((screen.getByRole('button', { name: 'Clear' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    await waitFor(() => expect(document.activeElement?.textContent).toBe('0 of 100 kept'));
  });

  it('rings the kept count it lands on after clearing, until focus moves on', async () => {
    render(<History />);
    const clear = screen.getByRole('button', { name: 'Clear' });
    clear.focus();
    const kept = screen.getByText('1 of 100 kept');
    const focus = vi.spyOn(kept, 'focus');
    fireEvent.click(clear);
    fireEvent.click(await screen.findByRole('button', { name: 'Clear history' }));

    expect(kept.textContent).toBe('0 of 100 kept');
    await waitFor(() => expect(document.activeElement).toBe(kept));
    expect(kept.hasAttribute('data-erp-landing')).toBe(true);
    expect(focus).toHaveBeenCalled();
    for (const [options] of focus.mock.calls) expect(options).toEqual({ preventScroll: true });

    kept.blur();
    await waitFor(() => expect(kept.hasAttribute('data-erp-landing')).toBe(false));
  });

  it('shows each mint to the second', () => {
    render(<History />);
    const time = document.querySelector('time');
    expect(time?.getAttribute('dateTime')).toBe(new Date(HISTORY[0]?.at ?? 0).toISOString());
    expect(time?.textContent).toMatch(/\d:\d{2}:\d{2}/);
  });
});

describe('PinsPanel', () => {
  afterEach(cleanup);

  it('keeps focus on the Remove buttons as pins go, then returns it to the label', async () => {
    render(<Pins />);
    const first = screen.getByRole('button', { name: 'Remove Order' });
    first.focus();
    fireEvent.click(first);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove Invoice' })),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Remove Invoice' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Pin label' })),
    );
    expect(screen.getByText(/No pins yet/)).toBeTruthy();
  });
});
