/**
 * @vitest-environment happy-dom
 */
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { GaugeIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ArrangeCell } from './ArrangeCell';

afterEach(cleanup);

function renderCell(onMove = vi.fn()) {
  render(
    <ArrangeCell
      id="revenue"
      title="Net revenue"
      icon={GaugeIcon}
      span="wide"
      first={false}
      last={false}
      onMove={onMove}
      onPlaceBefore={vi.fn()}
      onResize={vi.fn()}
      onHide={vi.fn()}
    >
      <p>Preview</p>
    </ArrangeCell>,
  );
}

function MovingCell() {
  const [last, setLast] = useState(false);
  return (
    <ArrangeCell
      id="revenue"
      title="Net revenue"
      icon={GaugeIcon}
      span="wide"
      first={false}
      last={last}
      onMove={(delta) => setLast(delta > 0)}
      onPlaceBefore={vi.fn()}
      onResize={vi.fn()}
      onHide={vi.fn()}
    >
      <p>Preview</p>
    </ArrangeCell>
  );
}

const iconClass = (name: string) =>
  screen.getByRole('button', { name }).querySelector('svg')?.getAttribute('class') ?? '';

describe('ArrangeCell', () => {
  it('mirrors the earlier and later arrows right to left, and nothing else', () => {
    renderCell();
    expect(iconClass('Move Net revenue earlier')).toContain('rtl:-scale-x-100');
    expect(iconClass('Move Net revenue later')).toContain('rtl:-scale-x-100');
    expect(iconClass('Hide Net revenue')).not.toContain('rtl:-scale-x-100');
  });

  it('moves the widget one step either way', () => {
    const onMove = vi.fn();
    renderCell(onMove);
    fireEvent.click(screen.getByRole('button', { name: 'Move Net revenue earlier' }));
    fireEvent.click(screen.getByRole('button', { name: 'Move Net revenue later' }));
    expect(onMove.mock.calls).toEqual([[-1], [1]]);
  });

  it('keeps focus on the arrows after a move, on the other one once it reaches the end', async () => {
    render(<MovingCell />);
    const earlier = screen.getByRole('button', { name: 'Move Net revenue earlier' });
    const later = screen.getByRole('button', { name: 'Move Net revenue later' });
    fireEvent.click(earlier);
    await waitFor(() => expect(document.activeElement).toBe(earlier));
    later.focus();
    fireEvent.click(later);
    expect(later).toHaveProperty('disabled', true);
    await waitFor(() => expect(document.activeElement).toBe(earlier));
  });
});
