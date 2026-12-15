import type { ErpTone } from '@erp/kit/entity';

/** A `Chip` tone from `@linearbits/sdk/ui`. */
export type ChipTone = 'default' | 'accent' | 'good' | 'warn' | 'bad';

/** An ERP status tone as the SDK `Chip` names it: `<Chip tone={CHIP_TONE[option.tone ?? 'neutral']}>`. */
export const CHIP_TONE: Readonly<Record<ErpTone, ChipTone>> = {
  neutral: 'default',
  accent: 'accent',
  good: 'good',
  warn: 'warn',
  bad: 'bad',
};
