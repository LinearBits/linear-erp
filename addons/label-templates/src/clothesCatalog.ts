import type { LabelTemplate } from './types.js';
import { clothesTemplatesPart1 } from './clothes/templatesPart1.js';
import { clothesTemplatesPart2 } from './clothes/templatesPart2.js';
import { clothesTemplatesPart3 } from './clothes/templatesPart3.js';
import { clothesTemplatesPart4 } from './clothes/templatesPart4.js';

export const CLOTHES_TEMPLATES: LabelTemplate[] = [
  ...clothesTemplatesPart1,
  ...clothesTemplatesPart2,
  ...clothesTemplatesPart3,
  ...clothesTemplatesPart4,
];
