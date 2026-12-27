import type { ErpFormPreset } from '@erp/kit/entity';

export const RMA_ITEM_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'unopened',
    label: 'Unopened, back on the shelf',
    category: 'Can be sold',
    description: 'Seal intact, sold again as new.',
    values: {
      condition: 'new',
      disposition: 'restock',
      description: 'Seal checked. Box undamaged.',
    },
  },
  {
    id: 'opened-complete',
    label: 'Opened, complete and clean',
    category: 'Can be sold',
    description: 'Checked and put back in stock.',
    values: {
      condition: 'opened',
      disposition: 'restock',
      description: 'All parts present. Tested and cleaned.',
    },
  },
  {
    id: 'repair',
    label: 'Needs a small repair first',
    category: 'Can be sold',
    description: 'Goes to the workshop, then back to stock.',
    values: {
      condition: 'defective',
      disposition: 'refurbish',
      description: 'Fault found:\nPart needed:',
    },
  },
  {
    id: 'supplier-warranty',
    label: 'Faulty, back to the supplier',
    category: 'Not sold again',
    description: 'Covered by the supplier’s warranty.',
    values: {
      condition: 'defective',
      disposition: 'return_to_vendor',
      description: 'Fault reported by the customer:\nSupplier claim number:',
    },
  },
  {
    id: 'damaged-shipping',
    label: 'Damaged on the way, scrap',
    category: 'Not sold again',
    description: 'Keep photos for the courier claim.',
    values: {
      condition: 'damaged',
      disposition: 'scrap',
      description: 'Damaged in delivery. Photos taken.\nCourier claim number:',
    },
  },
];
