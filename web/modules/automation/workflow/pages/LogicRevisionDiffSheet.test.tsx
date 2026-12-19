// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { diffRevisionContent, LogicRevisionDiffSheet } from './LogicRevisionDiffSheet';

afterEach(cleanup);

describe('LogicRevisionDiffSheet', () => {
  it('detects added, removed, and changed JSON paths', () => {
    const diffs = diffRevisionContent(
      { threshold: 100, legacy: true, nested: { a: 1 } },
      { threshold: 250, enabled: true, nested: { a: 2 } },
    );
    expect(diffs).toEqual([
      { path: 'enabled', kind: 'added', after: 'true' },
      { path: 'legacy', kind: 'removed', before: 'true' },
      { path: 'nested.a', kind: 'changed', before: '1', after: '2' },
      { path: 'threshold', kind: 'changed', before: '100', after: '250' },
    ]);
  });

  it('renders diff summary and entries when open', () => {
    render(
      <LogicRevisionDiffSheet
        revision={{
          id: 'rev-2',
          version: '2',
          status: 'published',
          summary: 'Raise threshold',
          createdAt: '2026-12-18T10:00:00Z',
          content: { threshold: 250 },
        }}
        baseline={{ threshold: 100 }}
        baselineLabel="v1"
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByText('Compare v2 against v1')).toBeTruthy();
    expect(screen.getByText('1 change')).toBeTruthy();
    expect(screen.getByText('threshold')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Line diff' }));
    expect(screen.getByText('v2 vs v1')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy diff' })).toBeTruthy();
  });
});
