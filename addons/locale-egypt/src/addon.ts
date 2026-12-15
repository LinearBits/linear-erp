import { defineAddon } from '@linearbits/sdk/addon';
import { accounts } from './accounts.js';
import { payrollBrackets } from './payroll.js';
import { postingAccounts } from './posting.js';
import { taxZones } from './tax.js';
import type { Locale } from './types.js';

export const locale: Locale = {
  id: 'eg',
  name: 'Egypt',
  country: 'EG',
  currency: 'EGP',
  accounts,
  postingAccounts,
  taxZones,
  payrollBrackets,
};

export const addon = defineAddon({
  id: 'locale-egypt',
  kind: 'locale',
  targetModule: 'finance',
  version: '1.0.3',
  title: 'Egypt Localization (EGP)',
  description: 'Bilingual Arabic/English chart of accounts, VAT zone, and payroll brackets for Egypt.',
  payload: locale,
});

export default addon;
