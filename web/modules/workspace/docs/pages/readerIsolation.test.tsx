// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import DocReaderPage from './DocReaderPage';

vi.mock('../components/MarkdownView', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../components/MarkdownView')>()),
  MarkdownView: () => {
    throw new Error('broken doc body');
  },
}));

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('doc reader isolation', () => {
  it('keeps the sidebar and pager working when the doc body fails to render', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(
      <MemoryRouter initialEntries={['/erp/docs/read/linear-erp/backend/architecture']}>
        <Routes>
          <Route path="/erp/docs/read/*" element={<DocReaderPage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(await screen.findByText('Could not show this doc.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByRole('navigation', { name: 'Docs in this section' })).toBeTruthy();
    expect(screen.getByRole('navigation', { name: 'More docs' })).toBeTruthy();
  });
});
