import { describe, expect, it, vi } from 'vitest';
import { isFieldEditable } from '@erp/kit/entity';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

import performance from './module';

describe('performance module', () => {
  it("changes a goal's status by edit only while it is a draft: the server refuses active to draft", () => {
    const goals = performance.entities?.find((surface) => surface.id === 'goals');
    const status = goals?.fields.find((field) => field.key === 'status');
    if (!goals || !status) throw new Error('no goal status field');
    expect(isFieldEditable(goals, status, { id: 'g1', status: 'draft' })).toBe(true);
    expect(isFieldEditable(goals, status, { id: 'g1', status: 'active' })).toBe(false);
  });
});
