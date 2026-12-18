import { describe, expect, it } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import {
  buildRoleAccessResources,
  filterRoleAccess,
  groupRoleAccess,
  summarizeRoleAccess,
} from './roleAccess';

const MODULES: readonly PlatformModule[] = [
  {
    id: 'sales',
    suite: 'commerce',
    title: 'Sales',
    description: 'Sales module',
    category: 'Sales',
    icon: (() => null) as unknown as PlatformModule['icon'],
    entities: [
      {
        id: 'invoices',
        entity: 'Invoice',
        title: 'Invoices',
        noun: 'Invoice',
        resource: 'invoices',
        fields: [],
      },
    ],
  },
  {
    id: 'finance',
    suite: 'finance',
    title: 'Finance',
    description: 'Finance module',
    category: 'Finance',
    icon: (() => null) as unknown as PlatformModule['icon'],
    entities: [
      {
        id: 'journals',
        entity: 'JournalEntry',
        title: 'Journals',
        noun: 'Journal',
        resource: 'journals',
        fields: [],
      },
    ],
  },
];

describe('roleAccess', () => {
  it('classifies allowed and denied actions from bootstrap permissions', () => {
    const resources = buildRoleAccessResources(MODULES, {
      invoices: { view: true, create: true, update: false, delete: false },
      journals: { view: false, create: false, update: false, delete: false },
    });
    const summary = summarizeRoleAccess(resources);
    expect(summary).toEqual({
      totalAreas: 2,
      allowedAreas: 1,
      partialAreas: 1,
      blockedAreas: 1,
      unrestricted: false,
    });
    expect(filterRoleAccess(resources, 'allowed', '').map((r) => r.key)).toEqual(['invoices']);
    expect(filterRoleAccess(resources, 'denied', 'journal').map((r) => r.key)).toEqual([
      'journals',
    ]);
    expect(groupRoleAccess(resources).map((g) => g.category)).toEqual(['Finance', 'Sales']);
  });

  it('marks unrestricted when permissions map is null (legacy workspace)', () => {
    const resources = buildRoleAccessResources(MODULES, null);
    expect(summarizeRoleAccess(resources).unrestricted).toBe(true);
  });
});
