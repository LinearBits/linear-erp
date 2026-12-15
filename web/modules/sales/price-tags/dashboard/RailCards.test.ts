import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { storageNote } from '../lib/storage';
import { STORAGE_BUDGET_BYTES, summarizeWorkspace } from './dashboardData';
import { WhatsNew, WorkspaceOverview } from './RailCards';

const SAVED = [
  {
    id: 'a',
    name: 'Ramadan offers',
    updatedAt: '2026-01-01T00:00:00.000Z',
    labelCount: 3,
    productCount: 12,
  },
];

function render(usageBytes: number, writable: boolean, projects = SAVED) {
  return renderToStaticMarkup(
    createElement(WorkspaceOverview, {
      summary: summarizeWorkspace(projects, 0, usageBytes, STORAGE_BUDGET_BYTES, writable),
    }),
  );
}

describe('WorkspaceOverview storage note', () => {
  it('stays quiet while there is room', () => {
    const html = render(STORAGE_BUDGET_BYTES / 10, true);
    expect(html).toContain(storageNote('ok'));
    expect(html).not.toContain('role="alert"');
  });

  it('warns as the budget fills, on the same scale and in the same words as the studio', () => {
    const amber = render(STORAGE_BUDGET_BYTES * 0.75, true);
    expect(amber).toContain('is-warn');
    expect(amber).toContain(storageNote('warn'));
    const red = render(STORAGE_BUDGET_BYTES * 0.92, true);
    expect(red).toContain('is-full');
    expect(red).toContain(storageNote('full'));
    expect(red).not.toContain('role="alert"');
  });

  it('says saved projects are safe when writes are blocked', () => {
    const html = render(STORAGE_BUDGET_BYTES, false);
    expect(html).toContain('role="alert"');
    expect(html).toContain('Browser storage is full');
    expect(html).toMatch(/saved projects are safe/i);
    // The meter must not read empty at the moment the origin is full.
    expect(html).toContain('5.0 MB of ~5.0 MB');
  });

  it("warns even when PriceTag's own share looks small", () => {
    // Another app on the origin can use up the quota.
    const html = render(1024, false);
    expect(html).toContain('Browser storage is full');
    expect(html).not.toContain(storageNote('ok'));
  });

  it('does not promise saved projects on a first run that cannot save', () => {
    const html = render(0, false, []);
    expect(html).toContain('role="alert"');
    expect(html).toContain('is-full');
    expect(html).toContain('can’t save right now');
    expect(html).not.toMatch(/saved projects are safe/i);
  });
});

describe('WhatsNew', () => {
  const render = (expanded: boolean) =>
    renderToStaticMarkup(createElement(WhatsNew, { expanded, onToggle: () => undefined }));
  const titles = (html: string) =>
    [...html.matchAll(/<strong>([^<]+)<\/strong>/g)].map((match) => match[1]);

  it('describes the retail production pass, not the art-direction one', () => {
    const html = render(true);
    expect(html).toContain('Faster pricing, photo matching, Arabic layouts');
    expect(html).not.toContain('Art-direction');
    expect(titles(html)).toEqual([
      'Adjust prices in bulk',
      'Match product photos',
      'Campaign preflight',
      'Bilingual badges',
      'Layers panel',
      'Find and replace',
      'Mirror layout (RTL)',
      'VAT and Gulf currencies',
      'Offer dates',
      'JPEG and WebP export',
    ]);
    expect(html).toContain('10 updates');
    expect(html).toContain('Show fewer');
  });

  it('shows six until expanded, with the full count on the toggle', () => {
    const html = render(false);
    expect(titles(html)).toHaveLength(6);
    expect(html).toContain('Show all 10 updates');
  });
});
