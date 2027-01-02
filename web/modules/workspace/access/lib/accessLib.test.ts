import { beforeAll, describe, expect, it } from 'vitest';
import { registerRbacAliases } from '@linearbits/sdk';
import { summarizePermissions } from './roles';
import {
  buildPeopleGrid,
  assignmentState,
  readAssignmentDirectory,
  gridRoleKey,
  cellKey,
} from './assignments';
import {
  buildMatrix,
  customRoleGrants,
  addedGrants,
  extraActions,
  grantFor,
  grants,
  indexGrants,
  roleReach,
  templateEntries,
} from './permissionMatrix';
import {
  deadLetterRetryLabel,
  deliveryOutcome,
  formatDuration,
  readDeliveries,
  successRate,
} from './webhookLogs';

const idx = (raw: unknown) => indexGrants(summarizePermissions(raw));

describe('permission matrix', () => {
  beforeAll(() => {
    registerRbacAliases({
      resources: {
        customers: 'customer',
        approvals: 'approvalworkflow',
      },
    });
  });

  it('lines up aliases and action synonyms on one canonical row', () => {
    const index = idx({ customers: { view: true, update: true }, approvals: ['approve'] });
    expect(grants(grantFor(index, 'customer'), 'edit')).toBe(true);
    expect(grants(grantFor(index, 'customer'), 'delete')).toBe(false);
    expect(extraActions(grantFor(index, 'approvalworkflow'))).toEqual(['approve']);
  });

  it('indexes custom rules once and keeps refusals ahead of explicit and inherited grants', () => {
    let reads = 0;
    const permissions = Array.from({ length: 100 }, (_, i) => ({
      get resource() {
        reads++;
        return `area-${i}`;
      },
      action: 'edit',
      granted: true,
    }));
    const index = customRoleGrants({
      base: { '*': ['admin'], customer: ['view', 'delete'] },
      scope: 'company',
      fields: [],
      ownRecords: [],
      permissions: [
        ...permissions,
        { resource: 'customer', action: 'edit', granted: true },
        { resource: 'customer', action: 'delete', granted: false },
        { resource: 'customer', action: 'delete', granted: true },
      ],
      never: [
        { resource: '*', action: 'export' },
        { resource: ' Customers ', action: 'EDIT' },
        { resource: 'approvals', action: '*' },
      ],
    });
    expect([...grantFor(index, 'customer').actions]).toEqual(['view']);
    expect(grants(grantFor(index, 'approvalworkflow'), 'view')).toBe(false);
    expect(grants(grantFor(index, 'area-51'), 'edit')).toBe(true);
    expect(grants(grantFor(index, 'area-51'), 'export')).toBe(false);
    expect(grants(grantFor(index, 'other'), 'export')).toBe(false);
    expect(reads).toBe(permissions.length);
  });

  it('treats a * row as every resource and admin as every action', () => {
    const owner = idx({ '*': { admin: true } });
    expect(grantFor(owner, 'invoice').all).toBe(true);
    expect(roleReach({ id: 'o', name: 'Owner', index: owner }).everything).toBe(true);
  });

  it('lets a row for an area replace the * row, as the server does', () => {
    const viewer = idx({ '*': { view: true }, sale: { create: true } });
    const sale = grantFor(viewer, 'sale');
    expect(grants(sale, 'create')).toBe(true);
    expect(grants(sale, 'view')).toBe(false);
    expect(grants(grantFor(viewer, 'product'), 'view')).toBe(true);
  });

  it('builds rows from every role, flags differences, and filters', () => {
    const roles = [
      { id: 'a', name: 'Cashier', index: idx({ sale: { view: true, create: true } }) },
      { id: 'b', name: 'Viewer', index: idx({ sale: { view: true }, product: { view: true } }) },
    ];
    const rows = buildMatrix(roles);
    expect(rows.map((r) => r.resource)).toEqual(['product', 'sale']);
    expect(rows.find((r) => r.resource === 'sale')!.differs).toBe(true);
    expect(buildMatrix(roles, { query: 'prod' }).map((r) => r.resource)).toEqual(['product']);
    expect(buildMatrix(roles, { differencesOnly: true }).length).toBe(2);
    const same = [roles[1]!, { ...roles[1]!, id: 'c' }];
    expect(buildMatrix(same, { differencesOnly: true })).toEqual([]);
  });

  it('lists what a template adds to its base role', () => {
    const base = idx({ sale: { view: true, create: true }, report: { view: true } });
    const next = idx({ sale: { view: true }, customer: { view: true, edit: true } });
    expect(addedGrants(base, next)).toEqual([
      { resource: 'customer', label: 'Customers', actions: ['edit', 'view'] },
    ]);
  });

  it('splits template grants the caller cannot pass on', () => {
    const { entries, withheld } = templateEntries(
      { customers: { view: true, edit: true }, billing: { view: true } },
      (p) => p !== 'billing:view',
    );
    expect(entries).toEqual([
      { resource: 'customer', action: 'edit', granted: true },
      { resource: 'customer', action: 'view', granted: true },
    ]);
    expect(withheld.map((e) => e.resource)).toEqual(['billing']);
  });
});

describe('role assignments', () => {
  const payload = {
    items: [
      {
        assignment: { id: 'a1', member_id: 'u1', role_type: 'Cashier', status: 'active' },
        assignment_ids: ['a1', 'a1b'],
        display_name: 'Mona',
        email: 'mona@example.com',
        effective: true,
      },
      {
        assignment: {
          id: 'a2',
          member_id: 'u1',
          role_type: 'manager',
          role_id: 'r9',
          status: 'active',
          expires_at: '2020-01-01T00:00:00Z',
        },
        role_name: 'Floor lead',
        email: 'mona@example.com',
      },
      { assignment: { id: 'a3', member_id: 'u2', role_type: 'cashier', status: 'pending' } },
      { assignment: {} },
    ],
    total: 3,
    active: 2,
    pending: 1,
  };

  it('reads the directory and merges ids', () => {
    const dir = readAssignmentDirectory(payload);
    expect(dir.rows).toHaveLength(3);
    expect(dir.rows[0]!.ids).toEqual(['a1', 'a1b']);
    expect(dir.rows[0]!.roleType).toBe('cashier');
    expect(dir.matched).toBe(3);
  });

  it('keeps a filter that matches nothing at zero', () => {
    const dir = readAssignmentDirectory({ items: [], total: 120, matched: 0 });
    expect(dir.total).toBe(120);
    expect(dir.matched).toBe(0);
  });

  it('works out each assignment state', () => {
    const [a, b, c] = readAssignmentDirectory(payload).rows;
    const now = new Date('2026-06-01T00:00:00Z');
    expect(assignmentState(a!, now)).toBe('active');
    expect(assignmentState(b!, now)).toBe('expired');
    expect(assignmentState(c!, now)).toBe('pending');
    expect(assignmentState({ ...a!, validFrom: '2027-01-01' }, now)).toBe('scheduled');
    expect(assignmentState({ ...a!, isActive: false }, now)).toBe('inactive');
  });

  it('draws people × roles', () => {
    const rows = readAssignmentDirectory(payload).rows;
    const grid = buildPeopleGrid(rows);
    expect(grid.people.map((p) => p.name)).toEqual(['Mona', 'Someone']);
    expect(grid.roles[0]!.label).toBe('Cashier');
    expect(grid.cells.get(cellKey('u1', gridRoleKey(rows[1]!)))).toHaveLength(1);
  });
});

describe('webhook deliveries', () => {
  it('reads the log and names each outcome', () => {
    const { rows, total } = readDeliveries({
      items: [
        { id: 'l1', event: 'sale.created', status_code: 200, success: true, duration_ms: 120 },
        { id: 'l2', event: 'sale.created', status_code: 0, success: false, dead_letter: true },
        { id: 'l3', success: false },
        { nope: true },
      ],
      total: 9,
    });
    expect(rows).toHaveLength(3);
    expect(total).toBe(9);
    expect(rows.map((r) => deliveryOutcome(r).tone)).toEqual(['good', 'bad', 'warn']);
  });

  it('formats rates and durations', () => {
    expect(successRate(3, 4)).toBe(75);
    expect(successRate(0, 0)).toBeNull();
    expect(formatDuration(0)).toBe('—');
    expect(formatDuration(240)).toBe('240 ms');
    expect(formatDuration(2400)).toBe('2.4 s');
  });

  it('names each dead-letter retry by event, host and time', () => {
    expect(deadLetterRetryLabel({ event: 'sale.created' })).toBe('Retry Sale made');
    expect(
      deadLetterRetryLabel({ event: 'sale.created', url: 'https://hooks.example.com/in' }),
    ).toBe('Retry Sale made to hooks.example.com');
    const early = deadLetterRetryLabel({
      event: 'sale.created',
      url: 'https://hooks.example.com/in',
      created_at: '2026-11-18T09:00:00Z',
    });
    const late = deadLetterRetryLabel({
      event: 'sale.created',
      url: 'https://hooks.example.com/in',
      created_at: '2026-11-19T09:00:00Z',
    });
    expect(early.startsWith('Retry Sale made to hooks.example.com, ')).toBe(true);
    expect(early).not.toBe(late);
    expect(deadLetterRetryLabel({ event: 'sale.created', created_at: 'not a date' })).toBe(
      'Retry Sale made',
    );
  });
});
