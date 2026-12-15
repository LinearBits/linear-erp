import type { TaxZone } from './types.js';

// The zone is the Egyptian companies' default zone. Its one rule is the
// standard VAT the ERP's country defaults charge in Egypt.
export const taxZones: TaxZone[] = [
  {
    id: 'eg-vat',
    name: 'Egypt',
    description: 'Egyptian VAT',
    countryCode: 'EG',
    isDefault: true,
    rules: [{ code: 'VAT', name: 'VAT', rate: 14 }],
  },
];
