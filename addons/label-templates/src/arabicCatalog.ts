import type { LabelTemplate } from './types.js';
import { arabicPostersPart1 } from './arabic/postersPart1.js';
import { arabicPostersPart2 } from './arabic/postersPart2.js';
import { arabicPostersPart3 } from './arabic/postersPart3.js';
import { arabicPostersPart4 } from './arabic/postersPart4.js';
import { arabicPostersPart5 } from './arabic/postersPart5.js';

export const ARABIC_TEMPLATES: readonly LabelTemplate[] = [
  ...arabicPostersPart1,
  ...arabicPostersPart2,
  ...arabicPostersPart3,
  ...arabicPostersPart4,
  ...arabicPostersPart5,
];
