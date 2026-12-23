/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PanelBoundary } from './PanelBoundary';
import { PanelResetContext } from './panelReset';

const crash = vi.hoisted(() => vi.fn());
vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: crash }));

let broken = true;
function Flaky() {
  if (broken) throw new Error('panel exploded');
  return <p>Pipeline rows</p>;
}

function Record({ id }: { readonly id: string }) {
  if (id === 'b') throw new Error('record b is broken');
  return <p>{`Record ${id}`}</p>;
}

beforeEach(() => {
  broken = true;
  crash.mockClear();
  vi.spyOn(console, 'error').mockImplementation(() => undefined);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('PanelBoundary', () => {
  it('contains a render error in a failure card, reports it, and retries', () => {
    render(
      <>
        <PanelBoundary what="the pipeline">
          <Flaky />
        </PanelBoundary>
        <p>Rest of the page</p>
      </>,
    );
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not show the pipeline.');
    expect(alert.textContent).toContain('The rest of the page still works.');
    expect(screen.getByText('Rest of the page')).toBeTruthy();
    expect(crash).toHaveBeenCalledWith(
      expect.objectContaining({ message: 'panel exploded' }),
      expect.objectContaining({ where: 'erp-panel', tags: { panel: 'the pipeline' } }),
    );
    broken = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(screen.getByText('Pipeline rows')).toBeTruthy();
  });

  it('is quiet and frameless when asked, and names an unnamed panel generically', () => {
    render(
      <PanelBoundary bare quiet>
        <Flaky />
      </PanelBoundary>,
    );
    expect(screen.queryByRole('alert')).toBeNull();
    const status = screen.getByRole('status');
    expect(status.textContent).toContain('This panel could not be shown.');
    expect(status.className).not.toContain('border');
  });

  it('clears itself when a reset key changes', () => {
    const view = render(
      <PanelBoundary resetKeys={['a']}>
        <Flaky />
      </PanelBoundary>,
    );
    expect(screen.getByRole('alert')).toBeTruthy();
    broken = false;
    view.rerender(
      <PanelBoundary resetKeys={['a']}>
        <Flaky />
      </PanelBoundary>,
    );
    expect(screen.getByRole('alert')).toBeTruthy();
    view.rerender(
      <PanelBoundary resetKeys={['b']}>
        <Flaky />
      </PanelBoundary>,
    );
    expect(screen.getByText('Pipeline rows')).toBeTruthy();
  });

  it('keeps a crash that a new reset key caused, reporting it once', () => {
    const at = (id: string) => (
      <PanelBoundary resetKeys={[id]}>
        <Record id={id} />
      </PanelBoundary>
    );
    const view = render(at('a'));
    view.rerender(at('b'));
    expect(crash).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('alert')).toBeTruthy();
    view.rerender(at('c'));
    expect(screen.getByText('Record c')).toBeTruthy();
    expect(crash).toHaveBeenCalledTimes(1);
  });

  it('clears itself when the screen changes (PanelResetContext)', () => {
    const on = (screenKey: string) => (
      <PanelResetContext.Provider value={screenKey}>
        <PanelBoundary what="the pipeline">
          <Flaky />
        </PanelBoundary>
      </PanelResetContext.Provider>
    );
    const view = render(on('t1::/erp/deals/1'));
    expect(screen.getByRole('alert')).toBeTruthy();
    broken = false;
    view.rerender(on('t1::/erp/deals/1'));
    expect(screen.getByRole('alert')).toBeTruthy();
    view.rerender(on('t1::/erp/deals/2'));
    expect(screen.getByText('Pipeline rows')).toBeTruthy();
  });

  it('moves lost focus to the retry, and back into the panel after it', () => {
    function Toggle() {
      const [on, setOn] = useState(false);
      if (on) throw new Error('chart exploded');
      return (
        <button tabIndex={0} type="button" onClick={() => setOn(true)}>
          Show chart
        </button>
      );
    }
    render(
      <PanelBoundary what="the chart">
        <Toggle />
      </PanelBoundary>,
    );
    const show = screen.getByRole('button', { name: 'Show chart' });
    show.focus();
    fireEvent.click(show);
    const retry = screen.getByRole('button', { name: 'Try again' });
    expect(document.activeElement).toBe(retry);
    fireEvent.click(retry);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Show chart' }));
  });

  it('leaves focus on the page when a panel crashes on a data update and nothing was focused', () => {
    const at = (id: string) => (
      <PanelBoundary what="the pipeline" resetKeys={[id]}>
        <Record id={id} />
      </PanelBoundary>
    );
    const view = render(at('a'));
    expect(document.activeElement).toBe(document.body);
    view.rerender(at('b'));
    expect(screen.getByRole('alert')).toBeTruthy();
    expect(document.activeElement).toBe(document.body);
  });

  it('lands on the section’s fold button after a retry when the panel has no control', () => {
    let mode: 'button' | 'crash' | 'text' = 'button';
    function Chart() {
      const [, rerender] = useState(0);
      if (mode === 'crash') throw new Error('chart exploded');
      if (mode === 'text') return <p>Chart drawn</p>;
      return (
        <button
          tabIndex={0}
          type="button"
          onClick={() => {
            mode = 'crash';
            rerender(1);
          }}
        >
          Show chart
        </button>
      );
    }
    render(
      <section className="erp-section">
        <header className="erp-section__head">
          <h2>
            <button tabIndex={0} type="button">
              Pipeline
            </button>
          </h2>
        </header>
        <div className="erp-section__body">
          <PanelBoundary what="the chart" bare>
            <Chart />
          </PanelBoundary>
        </div>
      </section>,
    );
    const show = screen.getByRole('button', { name: 'Show chart' });
    show.focus();
    fireEvent.click(show);
    const retry = screen.getByRole('button', { name: 'Try again' });
    expect(document.activeElement).toBe(retry);
    mode = 'text';
    fireEvent.click(retry);
    expect(screen.getByText('Chart drawn')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Pipeline' }));
  });

  it('never takes focus from a control elsewhere on the page', () => {
    const at = (id: string) => (
      <>
        <input aria-label="Note" />
        <PanelBoundary resetKeys={[id]}>
          <Record id={id} />
        </PanelBoundary>
      </>
    );
    const view = render(at('a'));
    const note = screen.getByLabelText('Note');
    note.focus();
    view.rerender(at('b'));
    expect(screen.getByRole('alert')).toBeTruthy();
    expect(document.activeElement).toBe(note);
  });

  it('draws a custom fallback with the retry and the error', () => {
    render(
      <PanelBoundary
        fallback={(retry, error) => (
          <button tabIndex={0} type="button" onClick={retry}>
            {`Reload (${error.message})`}
          </button>
        )}
      >
        <Flaky />
      </PanelBoundary>,
    );
    broken = false;
    fireEvent.click(screen.getByRole('button', { name: 'Reload (panel exploded)' }));
    expect(screen.getByText('Pipeline rows')).toBeTruthy();
  });
});
