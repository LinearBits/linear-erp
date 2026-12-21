/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { NavChord } from '@erp/kit/navChords';

const navigateToAppUrl = vi.hoisted(() => vi.fn());
vi.mock('@/lib/navigation/appRoute', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/navigation/appRoute')>()),
  navigateToAppUrl,
}));

import { useNavChords } from './useNavChords';

const CHORDS: NavChord[] = [
  { key: 'h', label: 'Dashboard', href: '/learn' },
  { key: 'c', label: 'Courses', href: '/learn/courses' },
];

function Harness({ enabled = true }: { enabled?: boolean }) {
  const { pending } = useNavChords(CHORDS, enabled);
  return (
    <>
      <output>{pending ? 'pending' : 'idle'}</output>
      <input aria-label="Search" />
    </>
  );
}

describe('useNavChords', () => {
  beforeEach(() => navigateToAppUrl.mockClear());
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  it('opens the target and keeps the second key from the page', () => {
    const pageKey = vi.fn();
    window.addEventListener('keydown', pageKey);
    render(<Harness />);
    fireEvent.keyDown(document.body, { key: 'g' });
    expect(screen.getByRole('status').textContent).toBe('pending');
    pageKey.mockClear();
    fireEvent.keyDown(document.body, { key: 'c' });
    window.removeEventListener('keydown', pageKey);
    expect(navigateToAppUrl).toHaveBeenCalledExactlyOnceWith('/learn/courses');
    expect(pageKey).not.toHaveBeenCalled();
    expect(screen.getByRole('status').textContent).toBe('idle');
  });

  it('leaves the letters of a scanned barcode alone while the register covers the page', () => {
    render(<Harness />);
    document.documentElement.dataset['posRegister'] = 'true';
    fireEvent.keyDown(document.body, { key: 'g' });
    fireEvent.keyDown(document.body, { key: 'c' });
    delete document.documentElement.dataset['posRegister'];
    expect(navigateToAppUrl).not.toHaveBeenCalled();
  });

  it('ignores typing, modified keys, and a disabled rail', () => {
    const view = render(<Harness />);
    fireEvent.keyDown(screen.getByLabelText('Search'), { key: 'g' });
    fireEvent.keyDown(document.body, { key: 'g', metaKey: true });
    expect(screen.getByRole('status').textContent).toBe('idle');
    view.rerender(<Harness enabled={false} />);
    fireEvent.keyDown(document.body, { key: 'g' });
    fireEvent.keyDown(document.body, { key: 'c' });
    expect(navigateToAppUrl).not.toHaveBeenCalled();
  });

  it('forgets a lone g after its timeout', () => {
    vi.useFakeTimers();
    render(<Harness />);
    fireEvent.keyDown(document.body, { key: 'g' });
    act(() => vi.advanceTimersByTime(2000));
    expect(screen.getByRole('status').textContent).toBe('idle');
    fireEvent.keyDown(document.body, { key: 'c' });
    expect(navigateToAppUrl).not.toHaveBeenCalled();
  });
});
