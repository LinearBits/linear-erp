import { describe, expect, it } from 'vitest';
import { foldArabic } from './arabicText';

describe('foldArabic', () => {
  it('drops harakat, Quranic marks and tatweel', () => {
    expect(foldArabic('إِعْــلَان')).toBe('اعلان');
    expect(foldArabic('قهـــوة')).toBe('قهوه');
    expect(foldArabic('الرَّحْمٰنِ')).toBe('الرحمن');
  });

  it('folds alef forms, alef maqsura and ta marbuta', () => {
    expect(foldArabic('أإآٱ')).toBe('اااا');
    expect(foldArabic('بسمتى')).toBe('بسمتي');
    expect(foldArabic('جبنة')).toBe('جبنه');
  });

  it('leaves Latin text, case and digits alone', () => {
    expect(foldArabic('Crème ١٢ AB')).toBe('Creme ١٢ AB');
  });
});
