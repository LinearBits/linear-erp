// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DOC_CATALOG } from '../content/catalog';
import { loadDoc } from '../lib/content';
import { parseMarkdown } from '../lib/markdown';
import { MarkdownView } from './MarkdownView';

vi.mock('../lib/highlight', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/highlight')>()),
  highlightCode: () => Promise.resolve(null),
}));

afterEach(cleanup);

function show(markdown: string) {
  const onAnchor = vi.fn();
  const view = render(
    <MemoryRouter>
      <MarkdownView
        blocks={parseMarkdown(markdown).blocks}
        source={{ kind: 'doc', id: 'linear-erp/backend/intro' }}
        onAnchor={onAnchor}
      />
    </MemoryRouter>,
  );
  return { ...view, onAnchor };
}

describe('MarkdownView', () => {
  it('renders headings with anchors, internal links as routes, and external links in a new tab', () => {
    const { container } = show(
      '## Setup\n\nSee [arch](./architecture.md) and [Go](https://go.dev/).\n',
    );
    expect(screen.getByRole('heading', { level: 2, name: /Setup/ }).id).toBe('setup');
    expect(screen.getByRole('link', { name: 'arch' }).getAttribute('href')).toBe(
      '/erp/docs/read/linear-erp/backend/architecture',
    );
    const external = screen.getByRole('link', { name: /Go/ });
    expect(external.getAttribute('target')).toBe('_blank');
    expect(external.getAttribute('rel')).toBe('noopener noreferrer');
    expect(container.querySelector('script')).toBeNull();
  });

  it('never renders raw HTML or javascript: links', () => {
    const { container } = show(
      '<img src=x onerror="alert(1)">\n\n[x](javascript:alert(1)) <b onclick="x()">bold</b>\n',
    );
    expect(container.querySelector('img')).toBeNull();
    expect(container.querySelector('[onclick]')).toBeNull();
    expect(container.querySelector('a[href^="javascript"]')).toBeNull();
    expect(screen.getByText(/Interactive MDX content/)).toBeTruthy();
  });

  it('renders admonitions, tables, and code blocks with a copy button', () => {
    show(':::tip\n\nUse it.\n\n:::\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\n```bash\nmake dev\n```\n');
    expect(screen.getByText('Tip')).toBeTruthy();
    expect(screen.getByRole('table')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy code' })).toBeTruthy();
    expect(screen.getByText('make dev')).toBeTruthy();
  });

  it('tells screen readers when a code block was copied', async () => {
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    show('```bash\nmake dev\n```\n');
    fireEvent.click(screen.getByRole('button', { name: 'Copy code' }));
    expect(writeText).toHaveBeenCalledWith('make dev');
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeTruthy();
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe('Code copied'),
    );
  });

  it('aligns table cells by logical direction and names the table by its columns', () => {
    show('| Name | Port | Notes |\n|:---|---:|---|\n| api | 8080 | main |\n');
    const columns = new Intl.ListFormat(undefined, { type: 'conjunction' }).format([
      'Name',
      'Port',
      'Notes',
    ]);
    expect(screen.getByRole('region', { name: `Table: ${columns}` })).toBeTruthy();
    const cells = screen.getAllByRole('cell');
    expect(cells[0]?.className).toContain('text-start');
    expect(cells[1]?.className).toContain('text-end');
    expect(cells[2]?.className).toContain('text-start');
  });

  it('renders every shipped doc without crashing', async () => {
    for (const entry of DOC_CATALOG) {
      const doc = await loadDoc(entry.id);
      expect(doc, entry.id).toBeDefined();
      const { container, unmount } = render(
        <MemoryRouter>
          <MarkdownView
            blocks={doc?.blocks ?? []}
            source={{ kind: 'doc', id: entry.id }}
            onAnchor={() => undefined}
          />
        </MemoryRouter>,
      );
      expect(container.querySelector('h1')?.textContent, entry.id).toBe(entry.title);
      expect(container.textContent, entry.id).not.toMatch(/undefined|\[object Object\]/);
      unmount();
    }
  });
});
