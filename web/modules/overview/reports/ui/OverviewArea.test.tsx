// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Figures } from './OverviewArea';

afterEach(cleanup);

const spoken = () => document.querySelector('[data-announcer="polite"]')?.textContent ?? '';

describe('Figures', () => {
  it('reports a failed area politely, so several failing areas do not raise several alerts', () => {
    const reload = vi.fn();
    render(
      <Figures view={null} resource={{ error: 'The server is unavailable', reload }}>
        {() => null}
      </Figures>,
    );
    expect(screen.queryByRole('alert')).toBeNull();
    const failure = screen.getByText('These figures could not load').closest('[role]');
    expect(failure?.getAttribute('role')).toBe('status');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it('speaks one message for several areas failing together', async () => {
    const failure = { error: 'The server is unavailable', reload: () => undefined };
    render(
      <>
        <Figures view={null} resource={failure}>
          {() => null}
        </Figures>
        <Figures view={null} resource={failure}>
          {() => null}
        </Figures>
      </>,
    );
    await waitFor(() => expect(spoken()).toBe('Some overview figures could not load.'));
  });

  it('shows the figures once read', () => {
    render(
      <Figures view={{ total: 3 }} resource={{ error: null, reload: () => undefined }}>
        {(v) => <p>{v.total} read</p>}
      </Figures>,
    );
    expect(screen.getByText('3 read')).toBeTruthy();
  });
});
