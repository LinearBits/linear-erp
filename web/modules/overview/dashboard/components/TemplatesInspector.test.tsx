// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({
  saveTemplate: vi.fn(),
  assignRole: vi.fn(),
}));

vi.mock('../lib/dashboardDesigner', () => ({
  saveRemoteDashboardTemplate: api.saveTemplate,
  assignRemoteDashboardToRole: api.assignRole,
}));
vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn(async () => ({ items: [] })) }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: { items: [{ id: 'role-1', name: 'Manager' }] },
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));

import { EMPTY_TEMPLATE_DRAFTS, TemplatesInspector } from './TemplatesInspector';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('TemplatesInspector concurrency guards', () => {
  it('disables all action buttons and ignores re-entrant calls while apply is in flight', async () => {
    let resolveApply!: () => void;
    const onApply = vi.fn(
      () =>
        new Promise<void>((res) => {
          resolveApply = res;
        }),
    );
    render(
      <TemplatesInspector
        tenantId="t1"
        companyId="c1"
        dashboardKey="main"
        canConfigure
        templates={[
          {
            id: 'tpl-1',
            dashboard_key: 'main',
            label: 'Ops Layout',
            scope: 'company',
            is_default: true,
            layout: { sections: [] },
          },
        ]}
        error={null}
        onRetry={vi.fn()}
        drafts={{ ...EMPTY_TEMPLATE_DRAFTS, label: 'My Layout', roleId: 'role-1' }}
        onDraftsChange={vi.fn()}
        onApplyTemplate={onApply}
      />,
    );

    const applyBtn = screen.getByRole('button', { name: 'Apply' }) as HTMLButtonElement;
    const saveBtn = screen.getByRole('button', { name: 'Save template' }) as HTMLButtonElement;
    const assignBtn = screen.getByRole('button', {
      name: 'Assign as role default',
    }) as HTMLButtonElement;

    fireEvent.click(applyBtn);
    expect(onApply).toHaveBeenCalledTimes(1);
    expect(saveBtn.disabled).toBe(true);
    expect(assignBtn.disabled).toBe(true);

    fireEvent.click(saveBtn);
    fireEvent.click(assignBtn);
    expect(api.saveTemplate).not.toHaveBeenCalled();
    expect(api.assignRole).not.toHaveBeenCalled();

    await act(async () => {
      resolveApply();
    });
    expect(saveBtn.disabled).toBe(false);
    expect(assignBtn.disabled).toBe(false);
  });
});
