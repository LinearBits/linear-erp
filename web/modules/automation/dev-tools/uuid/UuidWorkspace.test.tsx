// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { renderToString } from 'react-dom/server';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { BulkCard } from './BulkCard';
import { useUuidWorkspace } from './useUuidWorkspace';
import UuidWorkspace from './UuidWorkspace';
import { UuidGuide } from './UuidGuide';

describe('UuidWorkspace', () => {
  afterEach(cleanup);

  it('applies an exact batch size only after a valid submission and resets drafts on presets', () => {
    function Batch() {
      return <BulkCard uuid={useUuidWorkspace()} onFocus={() => undefined} />;
    }
    render(<Batch />);
    const size = screen.getByRole('spinbutton', { name: 'Exact batch size' }) as HTMLInputElement;
    const submit = screen.getByRole('button', { name: 'Set size' }) as HTMLButtonElement;
    fireEvent.change(size, { target: { value: '37' } });
    expect(screen.getByText('… 94 more')).toBeTruthy();
    fireEvent.click(submit);
    expect(screen.getByText('… 31 more')).toBeTruthy();
    fireEvent.change(size, { target: { value: '1001' } });
    expect(submit.disabled).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: '10' }));
    expect(size.value).toBe('10');
    expect(screen.getByText('… 4 more')).toBeTruthy();
  });

  it('finds and copies matching identifiers without regenerating the batch', () => {
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    function Batch() {
      return <BulkCard uuid={useUuidWorkspace()} onFocus={() => undefined} />;
    }
    render(<Batch />);
    const search = screen.getByLabelText('Find identifiers in batch');
    const first = document.querySelector('.bulk-preview > div')?.textContent ?? '';
    expect(first.length).toBeGreaterThan(30);
    fireEvent.change(search, { target: { value: first.toUpperCase() } });
    fireEvent.click(screen.getByRole('button', { name: 'Copy matching identifiers' }));
    expect(write).toHaveBeenCalledWith(first);
    fireEvent.change(search, { target: { value: 'unmatched' } });
    expect(screen.getByText('No matching identifiers')).toBeTruthy();
    fireEvent.change(search, { target: { value: '' } });
    expect(document.querySelector('.bulk-preview > div')?.textContent).toBe(first);
    write.mockRestore();
  });

  it('renders all five puzzle cards, each titled below the page heading', () => {
    const html = renderToString(<UuidWorkspace />);
    expect(html).toMatch(/class="[^"]*\berp-dev-tools dt-puzzle uuid-app\b/);
    for (const heading of [
      'Mint an identifier',
      'Read its anatomy',
      'Copy any shape',
      'Mint them in bulk',
      'Drop it into code',
    ]) {
      expect(html, `missing card: ${heading}`).toMatch(new RegExp(heading, 'i'));
    }
    // The ERP page owns the only <h1>; card titles stay <h2>.
    expect(html).not.toMatch(/<h1[\s>]/);
    expect(html).toMatch(/<h2[^>]*>Mint an identifier\.<\/h2>/);
  });
});

describe('UuidGuide', () => {
  it('carries every reference section, the FAQ, and the full version table', () => {
    const html = renderToString(<UuidGuide />);
    for (const heading of [
      'How to generate a UUID',
      'UUID versions at a glance',
      'What the anatomy decoder shows',
      'Every output format',
      'Collision odds',
      'Local generation and account sync',
      'Limits, and what this tool will not do',
      'Frequently asked questions',
    ]) {
      expect(html, `missing guide section: ${heading}`).toContain(heading.replace('&', '&amp;'));
    }
    expect(html).toMatch(/What is the difference between a UUID and a GUID\?/);
    expect(html).toMatch(/2\.71 quintillion/);
    for (const version of ['v1', 'v3', 'v4', 'v5', 'v6', 'v7', 'Nil', 'Max']) {
      expect(html, `version table missing ${version}`).toMatch(new RegExp(`>${version}</th>`));
    }
  });
});
