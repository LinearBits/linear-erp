const ARABIC_DIACRITICS = /[ؐ-ًؚ-ٰٟۖ-ۭ]/gu;
const ARABIC_TATWEEL = /ـ/gu;
const ARABIC_ALEF_VARIANTS = /[آأإٱ]/gu;
const ARABIC_ALEF_MAQSURA = /ى/gu;
const ARABIC_TA_MARBUTA = /ة/gu;

/**
 * Folds the Arabic spellings that search text and file names commonly disagree
 * on: harakat and other marks, tatweel, hamza and wasla alef forms, alef
 * maqsura and ta marbuta. Case and digits are left to the caller.
 */
export function foldArabic(value: string): string {
  return value
    .normalize('NFKD')
    .replace(ARABIC_DIACRITICS, '')
    .replace(/\p{M}/gu, '')
    .replace(ARABIC_TATWEEL, '')
    .replace(ARABIC_ALEF_VARIANTS, 'ا')
    .replace(ARABIC_ALEF_MAQSURA, 'ي')
    .replace(ARABIC_TA_MARBUTA, 'ه');
}
