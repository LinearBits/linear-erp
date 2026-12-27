import { describe, expect, it } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import { NOTICE_STAGES, type NoticeDraft } from './collections';
import {
  REMINDER_TONES,
  reminderFacts,
  reminderInTone,
  reminderTemplates,
} from './reminderTemplates';

const invoice = (number: string) => ({
  id: number,
  number,
  due: '2026-11-11',
  days_overdue: 20,
  amount: 90,
});
const draft: NoticeDraft = {
  customer_id: 'big',
  customer_name: 'Cairo Bakery',
  stage: 'reminder',
  days_overdue: 1,
  to: 'ap@bakery.example',
  subject: '',
  message: '',
  totals: [
    { currency: 'USD', overdue: 90, credits: 0, invoices: [invoice('INV-1'), invoice('INV-2')] },
  ],
  email_ready: true,
};

describe('reminder templates', () => {
  it('are complete for every stage', () => {
    for (const stage of NOTICE_STAGES) {
      expect(checkTemplatePack(reminderTemplates(stage)), stage).toEqual([]);
      expect(reminderTemplates(stage).every((item) => item.category === stage)).toBe(true);
    }
    expect(NOTICE_STAGES.flatMap(reminderTemplates).length).toBeGreaterThanOrEqual(12);
  });

  it('know the customer, the amount and the invoices', () => {
    expect(reminderFacts(draft)).toEqual({
      customer: 'Cairo Bakery',
      amount: '$90.00',
      late: '1 day',
      invoices: 'INV-1 and INV-2',
    });
  });

  it('leave nothing open in any tone, even with no names', () => {
    for (const stage of NOTICE_STAGES) {
      for (const tone of REMINDER_TONES) {
        const facts = { ...reminderFacts(draft), customer: '', company: '' };
        const { subject, message } = reminderInTone(stage, tone, facts);
        expect(`${subject}\n${message}`, `${stage} ${tone}`).not.toMatch(/\{\{|\[\[|\n{3}|@/);
        expect(subject.length).toBeLessThanOrEqual(200);
      }
    }
  });
});
