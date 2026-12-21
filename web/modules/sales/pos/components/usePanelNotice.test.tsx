// @vitest-environment happy-dom
import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { usePanelNotice } from './usePanelNotice';

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

let say: (text: string) => void;
function Till({ panel }: { panel: object | null }) {
  const it = usePanelNotice(panel);
  say = it.say;
  return <>{it.notice}</>;
}

it('speaks over the panel open now, and goes with it', () => {
  vi.useFakeTimers();
  const view = render(<Till panel={null} />);
  const early = say;
  const pay = {};
  view.rerender(<Till panel={pay} />);
  act(() => early('Not added'));
  expect(screen.getByRole('alert').textContent).toBe('Not added');
  view.rerender(<Till panel={{}} />);
  expect(screen.queryByRole('alert')).toBeNull();
  view.rerender(<Till panel={pay} />);
  act(() => vi.advanceTimersByTime(10_000));
  expect(screen.queryByRole('alert')).toBeNull();
});
