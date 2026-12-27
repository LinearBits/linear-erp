import type { DecisionTableDoc } from './model';

/** Tables to start a table of the company's own for workflows from. */
export interface DecisionTableStarter {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly sampleInput: Readonly<Record<string, unknown>>;
  readonly doc: DecisionTableDoc;
}

export const DECISION_TABLE_STARTERS: readonly DecisionTableStarter[] = [
  {
    id: 'volume-discount',
    name: 'Volume discount tiers',
    description: 'Tiered discount percent based on order amount and quantity.',
    sampleInput: { amount: 600, quantity: 12 },
    doc: {
      hitPolicy: 'first',
      inputs: ['amount', 'quantity'],
      outputs: ['discount_percent', 'tier_label'],
      rules: [
        {
          id: 'r1',
          description: 'Wholesale tier',
          when: { amount: { op: '>=', value: '1000' }, quantity: { op: '>=', value: '20' } },
          then: { discount_percent: '15', tier_label: 'Wholesale' },
        },
        {
          id: 'r2',
          description: 'Bulk tier',
          when: { amount: { op: '>=', value: '500' }, quantity: { op: 'any', value: '' } },
          then: { discount_percent: '10', tier_label: 'Bulk' },
        },
        {
          id: 'r3',
          description: 'Standard tier',
          when: { amount: { op: '>=', value: '100' }, quantity: { op: 'any', value: '' } },
          then: { discount_percent: '5', tier_label: 'Standard' },
        },
        {
          id: 'r4',
          description: 'Default',
          when: { amount: { op: 'any', value: '' }, quantity: { op: 'any', value: '' } },
          then: { discount_percent: '0', tier_label: 'Base' },
        },
      ],
    },
  },
  {
    id: 'approval-routing',
    name: 'Purchase approval routing',
    description: 'Routes expenses and purchase orders to the right approver role.',
    sampleInput: { amount: 4500, department: 'engineering' },
    doc: {
      hitPolicy: 'first',
      inputs: ['amount', 'department'],
      outputs: ['approver_role', 'auto_approve'],
      rules: [
        {
          id: 'r1',
          description: 'Executive threshold',
          when: { amount: { op: '>=', value: '10000' }, department: { op: 'any', value: '' } },
          then: { approver_role: 'finance_director', auto_approve: 'false' },
        },
        {
          id: 'r2',
          description: 'Manager threshold',
          when: { amount: { op: '>=', value: '1000' }, department: { op: 'any', value: '' } },
          then: { approver_role: 'manager', auto_approve: 'false' },
        },
        {
          id: 'r3',
          description: 'Auto-approve small spend',
          when: { amount: { op: '<', value: '1000' }, department: { op: 'any', value: '' } },
          then: { approver_role: 'none', auto_approve: 'true' },
        },
      ],
    },
  },
  {
    id: 'return-restocking',
    name: 'Return restocking fee',
    description: 'Computes return eligibility and restocking fee from age and condition.',
    sampleInput: { sale_age_days: 18, condition: 'opened' },
    doc: {
      hitPolicy: 'first',
      inputs: ['sale_age_days', 'condition'],
      outputs: ['allowed', 'restocking_fee_pct'],
      rules: [
        {
          id: 'r1',
          description: 'Outside 30-day window',
          when: { sale_age_days: { op: '>', value: '30' }, condition: { op: 'any', value: '' } },
          then: { allowed: 'false', restocking_fee_pct: '0' },
        },
        {
          id: 'r2',
          description: 'Opened box fee',
          when: {
            sale_age_days: { op: '<=', value: '30' },
            condition: { op: '==', value: 'opened' },
          },
          then: { allowed: 'true', restocking_fee_pct: '10' },
        },
        {
          id: 'r3',
          description: 'Unopened full refund',
          when: { sale_age_days: { op: '<=', value: '30' }, condition: { op: 'any', value: '' } },
          then: { allowed: 'true', restocking_fee_pct: '0' },
        },
      ],
    },
  },
];
