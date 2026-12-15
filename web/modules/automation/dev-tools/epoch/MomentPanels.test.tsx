// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { BookmarksPanel, CountdownPanel } from './MomentPanels';
import type { Bookmark, Countdown } from './sidebar-tools';

const BOOKMARKS: Bookmark[] = [
  { id: 'a', label: 'Launch', moment: 1_700_000_000_000, zone: 'UTC' },
  { id: 'b', label: 'Freeze', moment: 1_700_100_000_000, zone: 'UTC' },
];

function Bookmarks() {
  const [bookmarks, setBookmarks] = useState(BOOKMARKS);
  return (
    <BookmarksPanel
      label=""
      onLabelChange={() => undefined}
      onAdd={() => undefined}
      bookmarks={bookmarks}
      onJumpTo={() => undefined}
      onRemove={(id) => setBookmarks((list) => list.filter((entry) => entry.id !== id))}
      onClose={() => undefined}
    />
  );
}

const COUNTDOWNS: Countdown[] = [
  { id: 'a', label: 'Release', target: 1_900_000_000_000, alarm: true },
  { id: 'b', label: 'Freeze', target: 1_900_100_000_000, alarm: false },
];

function Countdowns() {
  const [countdowns, setCountdowns] = useState(COUNTDOWNS);
  return (
    <CountdownPanel
      label=""
      onLabelChange={() => undefined}
      target=""
      onTargetChange={() => undefined}
      onAdd={() => undefined}
      countdowns={countdowns}
      now={1_800_000_000_000}
      onToggleAlarm={() => undefined}
      onRemove={(id) => setCountdowns((list) => list.filter((entry) => entry.id !== id))}
      onClose={() => undefined}
    />
  );
}

describe('MomentPanels', () => {
  afterEach(cleanup);

  it('keeps focus in the list as bookmarks are removed, then returns it to the label', async () => {
    render(<Bookmarks />);
    const first = screen.getByRole('button', { name: 'Remove Launch' });
    first.focus();
    fireEvent.click(first);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove Freeze' })),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Remove Freeze' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Bookmark label' })),
    );
    expect(screen.getByText(/No bookmarks yet/)).toBeTruthy();
  });

  it('moves focus to the next countdown Remove button, past its alarm toggle', async () => {
    render(<Countdowns />);
    const first = screen.getByRole('button', { name: 'Remove Release' });
    first.focus();
    fireEvent.click(first);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove Freeze' })),
    );
  });

  it('adds a countdown when Enter submits the form', () => {
    const onAdd = vi.fn();
    render(
      <CountdownPanel
        label="Release"
        onLabelChange={() => undefined}
        target="2030-01-01T09:00"
        onTargetChange={() => undefined}
        onAdd={onAdd}
        countdowns={[]}
        now={0}
        onToggleAlarm={() => undefined}
        onRemove={() => undefined}
        onClose={() => undefined}
      />,
    );
    fireEvent.submit(screen.getByRole('textbox', { name: 'Countdown label' }));
    expect(onAdd).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText('Countdown target').hasAttribute('required')).toBe(true);
  });
});
