import type { ErpFieldOption } from '@erp/kit/entity';

export const NEXT_STEP_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'Call back', label: 'Call back' },
  { value: 'Send prices', label: 'Send prices' },
  { value: 'Send a quote', label: 'Send a quote' },
  { value: 'Send samples', label: 'Send samples' },
  { value: 'Book a visit', label: 'Book a visit' },
  { value: 'Reply by email', label: 'Reply by email' },
  { value: 'Ask if they decided', label: 'Ask if they decided' },
];
