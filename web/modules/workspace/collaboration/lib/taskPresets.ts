import type { ErpFormPreset } from '@erp/kit/entity';

export const TASK_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'quick-follow-up',
    label: 'Quick follow-up',
    description: 'A half-hour check-in, medium priority.',
    values: { priority: 'medium', progress: 0, estimated_hours: 0.5 },
  },
  {
    id: 'urgent-today',
    label: 'Urgent today',
    description: 'Something is blocked and needs an hour now.',
    values: { priority: 'urgent', progress: 0, estimated_hours: 1 },
  },
  {
    id: 'client-deliverable',
    label: 'Client deliverable',
    description: 'Half a day of work a customer is waiting for, high priority.',
    values: { priority: 'high', progress: 0, estimated_hours: 4 },
  },
  {
    id: 'when-there-is-time',
    label: 'When there is time',
    description: 'A useful improvement with no deadline, low priority.',
    values: { priority: 'low', progress: 0, estimated_hours: 2 },
  },
];
