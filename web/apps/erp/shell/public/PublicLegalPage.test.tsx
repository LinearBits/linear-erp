// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, it, expect, vi } from 'vitest';
import { PublicLegalPage } from './PublicLegalPage';
import { getLegalDocument, SECURITY_COMPLIANCE_CARDS } from './data/legal';

vi.mock('./PublicSiteFrame', () => ({
  PublicSiteFrame: ({ children }: { children: ReactNode }) => children,
}));
afterEach(cleanup);

function show(slug: string) {
  render(
    <MemoryRouter initialEntries={['/' + slug]}>
      <Routes>
        <Route path="/:slug" element={<PublicLegalPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

it.each(['privacy', 'terms', 'cookies', 'security'])(
  'keeps each %s section reachable in the outline and compact picker',
  (slug) => {
    show(slug);
    const doc = getLegalDocument(slug);
    if (!doc) throw Error('Missing document');
    expect(screen.getByRole('heading', { level: 1, name: doc.title })).toBeTruthy();
    const nav = within(screen.getByRole('navigation', { name: 'On this page' }));
    for (const section of doc.sections) {
      expect(nav.getByRole('link', { name: section.title }).getAttribute('href')).toBe(
        '#' + section.id,
      );
      expect(nav.getByRole('option', { name: section.title })).toBeTruthy();
      const region = screen.getByRole('region', { name: section.title });
      expect(Array.from(region.querySelectorAll('p'), (p) => p.textContent)).toEqual(
        section.paragraphs,
      );
    }
    if (slug === 'security')
      for (const card of SECURITY_COMPLIANCE_CARDS)
        expect(screen.getByText(card.title)).toBeTruthy();
  },
);

it('omits the contents list for unknown documents', () => {
  show('missing');
  expect(screen.getByText('Legal document not found')).toBeTruthy();
  expect(screen.queryByRole('navigation')).toBeNull();
});
