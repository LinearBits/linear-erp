// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { EMPTY_TEMPLATE_DRAFTS, TemplatesInspector } from './TemplatesInspector';

afterEach(cleanup);

it('shows loading, not "none saved", until the templates arrive', () => {
  const inspector = (templates: readonly never[] | undefined) => (
    <TemplatesInspector
      tenantId="t1"
      companyId="c1"
      dashboardKey="home"
      canConfigure={false}
      templates={templates}
      error={null}
      onRetry={vi.fn()}
      drafts={EMPTY_TEMPLATE_DRAFTS}
      onDraftsChange={vi.fn()}
    />
  );
  const { rerender } = render(inspector(undefined));
  expect(screen.getByRole('status', { name: 'Loading the templates' })).toBeTruthy();
  expect(screen.queryByText('No templates saved yet')).toBeNull();
  expect(screen.getByRole('heading', { name: 'Saved templates' })).toBeTruthy();
  rerender(inspector([]));
  expect(screen.getByText('No templates saved yet')).toBeTruthy();
});
