// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { WorldCard } from './EpochCards';
import { useEpochWorkspace } from './useEpochWorkspace';

function World() {
  const epoch = useEpochWorkspace();
  return <WorldCard epoch={epoch} onFocus={() => undefined} />;
}

const ADD_CITY = 'Add a city to the world clock';

describe('WorldCard', () => {
  afterEach(() => {
    cleanup();
    window.localStorage.clear();
  });

  it('keeps focus on the added cities as they are removed, then returns it to Add a city', async () => {
    render(<World />);
    fireEvent.change(await screen.findByRole('combobox', { name: ADD_CITY }), {
      target: { value: 'Europe/Paris' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: ADD_CITY }), {
      target: { value: 'Asia/Dubai' },
    });

    const first = screen.getByRole('button', { name: 'Remove Paris' });
    first.focus();
    fireEvent.click(first);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove Dubai' })),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Remove Dubai' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('combobox', { name: ADD_CITY })),
    );
    expect(screen.queryByRole('button', { name: /^Remove / })).toBeNull();
  });
});
