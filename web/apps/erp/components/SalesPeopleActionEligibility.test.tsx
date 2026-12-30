// @vitest-environment happy-dom
import { cleanup, renderHook } from '@testing-library/react';
import type { PlatformModule } from '@linearbits/sdk';
import { afterEach, expect, it, vi } from 'vitest';
import { actionAvailable, type ErpActionContext } from '@erp/kit/actionRules';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { useEntityRowActions } from './useEntityRowActions';

const permission = vi.hoisted(() => ({ denied: '' }));
const viewer: ErpActionContext = {
  userId: 'qa-operator',
  employeeIds: ['qa-employee'],
  roles: ['tenant_admin'],
  now: new Date('2027-01-12T12:00:00Z'),
};

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (name: string) => name !== permission.denied,
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useActionAvailable: () => (action: ErpEntityAction, record: ErpRecord) =>
    actionAvailable(action, record, viewer),
}));
vi.mock('./useReviewResource', () => ({
  useReviewResource: () => ({ data: { archivable: true, can_delete: false } }),
}));

const modules = Object.values(
  import.meta.glob<PlatformModule>(
    ['../../../modules/sales/*/module.ts', '../../../modules/people/*/module.ts'],
    { eager: true, import: 'default' },
  ),
);
const cases = modules.flatMap((module) =>
  (module.entities ?? []).flatMap((surface) =>
    (surface.actions ?? []).map((action) => ({
      route: '/erp/' + module.id + '/' + surface.id,
      surface,
      action,
    })),
  ),
);

afterEach(() => {
  permission.denied = '';
  cleanup();
});

it.each(cases)(
  '$route/$action.id reaches the eligible record action list only in an allowed state',
  ({ surface, action }) => {
    const record: ErpRecord = {
      id: 'qa-record',
      [surface.statusField ?? 'status']: action.from?.[0] ?? 'active',
      employee_id: action.id === 'acknowledge' ? 'qa-employee' : 'other-employee',
      created_by_id: 'other-user',
    };
    const { result, rerender } = renderHook(() => useEntityRowActions(surface, false));
    expect(result.current.actionsFor(record)).toContain(action);
    expect(result.current.actionsFor({ ...record, archived: true })).not.toContain(action);
    if (action.from?.length) {
      expect(
        result.current.actionsFor({
          ...record,
          [surface.statusField ?? 'status']: 'unsupported-state',
        }),
      ).not.toContain(action);
    }
    permission.denied = action.permission ?? surface.resource + ':edit';
    rerender();
    expect(result.current.actionsFor(record)).not.toContain(action);
  },
);
