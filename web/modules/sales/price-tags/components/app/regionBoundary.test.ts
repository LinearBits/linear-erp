// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { createElement, useState, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { CardBoundary, DialogBoundary, RegionFallback, regionFallback } from './RegionBoundary';

const crash = vi.hoisted(() => vi.fn());
vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: crash }));

const boom = new Error('Cannot read properties of undefined');

function markup(node: ReactNode): string {
  return renderToStaticMarkup(node as never);
}

let broken = true;
function Flaky({ text = 'panel' }: { text?: string }) {
  if (broken) throw boom;
  return createElement('p', null, text);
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

describe('studio regions behind PanelBoundary', () => {
  it('renders the children until something throws, then the studio fallback', () => {
    render(
      createElement(PanelBoundary, {
        what: 'the properties panel',
        fallback: regionFallback('properties panel'),
        children: createElement(Flaky),
      }),
    );

    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('This properties panel can’t be shown.');
    expect(alert.textContent).toContain('Cannot read properties of undefined');
    expect(crash).toHaveBeenCalledWith(
      boom,
      expect.objectContaining({ tags: { panel: 'the properties panel' } }),
    );

    broken = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(screen.getByText('panel')).toBeTruthy();
  });

  it('hands focus to Try again when the crash took the focused control, and back after a retry', () => {
    function Breaker() {
      const [broke, setBroke] = useState(false);
      if (broke) throw boom;
      return createElement('button', { type: 'button', onClick: () => setBroke(true) }, 'Break');
    }
    render(
      createElement(PanelBoundary, {
        what: 'the create panel',
        fallback: regionFallback('create panel'),
        children: createElement(Breaker),
      }),
    );

    const trigger = screen.getByRole('button', { name: 'Break' });
    trigger.focus();
    fireEvent.click(trigger);
    expect(screen.getByRole('alert').textContent).toContain('This create panel can’t be shown.');
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Try again' }));

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Break' }));
  });

  it('draws a broken card as a compact tile and clears it when the entry changes', () => {
    function Row() {
      const [entry, setEntry] = useState(1);
      return createElement(
        'div',
        null,
        createElement('button', { type: 'button', onClick: () => setEntry(2) }, 'Next entry'),
        createElement(CardBoundary, {
          name: 'template card',
          resetKey: entry,
          children: createElement(Flaky, { text: `card ${entry}` }),
        }),
      );
    }
    render(createElement(Row));

    expect(document.querySelector('.region-fallback--compact')).not.toBeNull();
    expect(screen.getByRole('alert').textContent).toContain('This template card can’t be shown.');

    broken = false;
    fireEvent.click(screen.getByRole('button', { name: 'Next entry' }));
    expect(screen.getByText('card 2')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('lets a broken dialog be closed, even one that stays mounted while closed', () => {
    function Studio() {
      const [open, setOpen] = useState(true);
      return createElement(DialogBoundary, {
        name: 'Find and replace',
        onClose: () => setOpen(false),
        children: open ? createElement(Flaky) : createElement('p', null, 'closed'),
      });
    }
    render(createElement(Studio));

    const sheet = screen.getByRole('alertdialog', { name: 'Find and replace couldn’t be opened' });
    expect(sheet.textContent).toContain('This Find and replace dialog can’t be shown.');

    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByText('closed')).toBeTruthy();
  });
});

describe('RegionFallback', () => {
  it('is an alert, in UK English, with a way forward', () => {
    const html = markup(
      createElement(RegionFallback, {
        name: 'design',
        error: boom,
        retry: () => undefined,
      }),
    );

    expect(html).toContain('role="alert"');
    expect(html).toContain('This design can’t be shown.');
    expect(html).toContain('the rest of the studio still works');
    expect(html).toContain('<button');
  });

  it('drops the explanation and the details in a compact tile', () => {
    const html = markup(
      createElement(RegionFallback, {
        name: 'template card',
        error: boom,
        retry: () => undefined,
        compact: true,
      }),
    );

    expect(html).toContain('region-fallback--compact');
    expect(html).toContain('This template card can’t be shown.');
    expect(html).not.toContain('the rest of the studio still works');
  });

  it('says nothing technical when the error had nothing to say', () => {
    const html = markup(
      createElement(RegionFallback, {
        name: 'design',
        error: new Error(''),
        retry: () => undefined,
      }),
    );

    expect(html).not.toContain('Technical details');
  });
});
