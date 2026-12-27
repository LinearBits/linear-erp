import type { TemplateValues } from '@linearbits/shared/templates';
import type { ErpRecord } from '@erp/kit/entity';
import type { LetterCategory } from './letters/letterParts';

export type LetterReader = 'employee' | 'customer' | 'supplier' | 'other';

export const READERS: readonly {
  readonly value: LetterReader;
  readonly label: string;
  readonly entity: string;
  readonly permission: string;
}[] = [
  { value: 'employee', label: 'Employee', entity: 'Employee', permission: 'employees:view' },
  { value: 'customer', label: 'Customer', entity: 'Customer', permission: 'customers:view' },
  { value: 'supplier', label: 'Supplier', entity: 'Vendor', permission: 'vendor:view' },
  { value: 'other', label: 'Someone else', entity: '', permission: '' },
];

/** Who a letter of this group usually goes to. */
export function usualReader(category: string | undefined, id = ''): LetterReader {
  if (id === 'letter-offer') return 'other';
  const readers: Partial<Record<LetterCategory, LetterReader>> = {
    customer: 'customer',
    supplier: 'supplier',
    general: 'other',
  };
  return readers[category as LetterCategory] ?? (category ? 'employee' : 'other');
}

const text = (value: unknown): string =>
  typeof value === 'string' ? value.trim() : typeof value === 'number' ? String(value) : '';
const day = (value: unknown): string => /^\d{4}-\d{2}-\d{2}/.exec(text(value))?.[0] ?? '';
const amount = (value: unknown): string => (Number(value) > 0 ? String(Number(value)) : '');
const words = (value: unknown): string => {
  const plain = text(value).replaceAll('_', ' ');
  return plain && plain[0]?.toUpperCase() + plain.slice(1);
};
const place = (record: ErpRecord, street: string, city: string): string =>
  [text(record[street]), text(record[city]), text(record['country'])].filter(Boolean).join(', ');

const PERIODS: Readonly<Record<string, readonly [string, string]>> = {
  monthly: ['month', 'الشهري'],
  annual: ['year', 'السنوي'],
  hourly: ['hour', ''],
};

/** Pay reaches a letter only for people who may see pay; the server leaves it out for others too. */
function payFacts(record: ErpRecord): TemplateValues {
  const kind = text(record['salary_type']) || 'monthly';
  const salary = amount(record[kind === 'hourly' ? 'hourly_rate' : 'salary']);
  const [period, arabic] = PERIODS[kind] ?? ['', ''];
  return salary ? { salary, pay_period: period, pay_period_ar: arabic } : {};
}

export function readerFacts(
  reader: LetterReader,
  record: ErpRecord | null | undefined,
  known: {
    readonly canSeePay: boolean;
    readonly department?: string | undefined;
    readonly manager?: string | undefined;
  },
): TemplateValues {
  if (!record || reader === 'other') return {};
  if (reader === 'employee') {
    return {
      employee: text(record['full_name']),
      job_title: text(record['job_title']),
      department: known.department,
      manager: known.manager,
      employee_number: text(record['employee_number']),
      employment_type: words(record['employment_type']),
      start_date: day(record['hire_date']),
      end_date: day(record['termination_date']),
      probation_end: day(record['probation_end_date']),
      address: place(record, 'address', 'city'),
      ...(known.canSeePay ? payFacts(record) : {}),
    };
  }
  if (reader === 'customer') {
    return {
      customer: text(record['full_name']),
      address: place(record, 'address', 'shipping_city'),
      amount_due: amount(record['account_balance']),
    };
  }
  return {
    supplier: text(record['name']),
    contact: text(record['contact_name']),
    address: place(record, 'address', 'city'),
  };
}

export interface Letterhead {
  readonly name: string;
  readonly lines: readonly string[];
  readonly email: string;
  readonly phone: string;
  readonly logoUrl: string;
}

export function letterhead(record: ErpRecord | null | undefined, fallback: string): Letterhead {
  const company: ErpRecord = record ?? {};
  const phone = text(company['phone']);
  const email = text(company['email']);
  const taxId = text(company['tax_id']);
  const logo = text(company['logo_url']);
  return {
    name: text(company['legal_name']) || text(company['name']) || fallback,
    lines: [
      place(company, 'address', 'city'),
      [phone, email, text(company['website'])].filter(Boolean).join(' · '),
      taxId && `Tax ID ${taxId}`,
    ].filter(Boolean),
    email,
    phone,
    logoUrl: /^https?:\/\//.test(logo) ? logo : '',
  };
}
