import type { BlockLanguage } from './adBlocks';

export type BadgeLanguage = BlockLanguage;

export const BADGE_LANGUAGES: ReadonlyArray<{
  value: BadgeLanguage;
  label: string;
  title: string;
  /** Set when the label itself is in that language. */
  lang?: string | undefined;
}> = [
  { value: 'en', label: 'English', title: 'English wording' },
  { value: 'ar', label: 'العربية', title: 'Arabic wording', lang: 'ar' },
  { value: 'bilingual', label: 'Bilingual', title: 'Arabic over English' },
];

export const BADGE_MIME = 'application/x-pricetag-badge';

export type BadgeId =
  | 'new'
  | 'sale'
  | 'halal'
  | 'organic'
  | 'gluten-free'
  | 'sugar-free'
  | 'vegan'
  | 'fresh-today'
  | 'best-seller'
  | 'limited-offer'
  | 'made-in-egypt'
  | 'last-chance'
  | 'ramadan-ribbon'
  | 'eid-badge'
  | 'name-lockup';

export type BadgeShape = 'pill' | 'tag' | 'circle' | 'burst' | 'ribbon';

export interface BadgeDefinition {
  id: BadgeId;
  group: 'claims' | 'seasonal';
  /** Panel and layer name. */
  name: string;
  /** Printed English wording; may hold {tokens}. */
  en: string;
  /** Printed Arabic wording; may hold {tokens}. */
  ar: string;
  description: string;
  /** Claims only; seasonal blocks lay themselves out. */
  shape?: BadgeShape | undefined;
  /** Offers take the brand's offer colour, claims its primary. */
  tone: 'offer' | 'claim';
  /** Main fill until the brand kit is customised. */
  color: string;
  /** Secondary fill (crescent, burst, rule) until the kit is customised. */
  ornament?: string | undefined;
  /** Preferred copy colour on the main fill, when it reads well. */
  ink?: string | undefined;
  /** Always sets both languages, whatever the toggle says. */
  bilingualOnly?: boolean | undefined;
}

export const GOLD = '#d8aa3e';
export const INK = '#111827';

export const BADGES: readonly BadgeDefinition[] = [
  {
    id: 'new',
    group: 'claims',
    name: 'New',
    en: 'NEW',
    ar: 'جديد',
    description: 'Starburst for new arrivals',
    shape: 'burst',
    tone: 'offer',
    color: '#e11d48',
  },
  {
    id: 'sale',
    group: 'claims',
    name: 'Sale',
    en: 'SALE',
    ar: 'تخفيضات',
    description: 'Bold sale tag',
    shape: 'tag',
    tone: 'offer',
    color: '#dc2626',
  },
  {
    id: 'halal',
    group: 'claims',
    name: 'Halal',
    en: 'HALAL',
    ar: 'حلال',
    description: 'Round halal seal',
    shape: 'circle',
    tone: 'claim',
    color: '#047857',
  },
  {
    id: 'organic',
    group: 'claims',
    name: 'Organic',
    en: 'ORGANIC',
    ar: 'عضوي',
    description: 'Organic produce pill',
    shape: 'pill',
    tone: 'claim',
    color: '#4d7c0f',
  },
  {
    id: 'gluten-free',
    group: 'claims',
    name: 'Gluten free',
    en: 'GLUTEN FREE',
    ar: 'خالٍ من الجلوتين',
    description: 'Dietary claim pill',
    shape: 'pill',
    tone: 'claim',
    color: '#b45309',
  },
  {
    id: 'sugar-free',
    group: 'claims',
    name: 'Sugar free',
    en: 'SUGAR FREE',
    ar: 'خالٍ من السكر',
    description: 'Dietary claim pill',
    shape: 'pill',
    tone: 'claim',
    color: '#0369a1',
  },
  {
    id: 'vegan',
    group: 'claims',
    name: 'Vegan',
    en: 'VEGAN',
    ar: 'نباتي',
    description: 'Round plant-based seal',
    shape: 'circle',
    tone: 'claim',
    color: '#15803d',
  },
  {
    id: 'fresh-today',
    group: 'claims',
    name: 'Fresh today',
    en: 'FRESH TODAY',
    ar: 'طازج اليوم',
    description: 'Bakery and produce pill',
    shape: 'pill',
    tone: 'claim',
    color: '#0f766e',
  },
  {
    id: 'best-seller',
    group: 'claims',
    name: 'Best seller',
    en: 'BEST SELLER',
    ar: 'الأكثر مبيعاً',
    description: 'Gold ribbon for favourites',
    shape: 'ribbon',
    tone: 'offer',
    color: GOLD,
    ink: INK,
  },
  {
    id: 'limited-offer',
    group: 'claims',
    name: 'Limited offer',
    en: 'LIMITED OFFER',
    ar: 'عرض محدود',
    description: 'Time-boxed offer pill',
    shape: 'pill',
    tone: 'offer',
    color: '#7c3aed',
  },
  {
    id: 'made-in-egypt',
    group: 'claims',
    name: 'Made in Egypt',
    en: 'MADE IN EGYPT',
    ar: 'صنع في مصر',
    description: 'Local origin tag',
    shape: 'tag',
    tone: 'claim',
    color: '#172033',
  },
  {
    id: 'last-chance',
    group: 'claims',
    name: 'Last chance',
    en: 'LAST CHANCE',
    ar: 'فرصة أخيرة',
    description: 'Clearance ribbon',
    shape: 'ribbon',
    tone: 'offer',
    color: '#b91c1c',
  },
  {
    id: 'ramadan-ribbon',
    group: 'seasonal',
    name: 'Ramadan Kareem',
    en: 'RAMADAN KAREEM',
    ar: 'رمضان كريم',
    description: 'Ribbon with a crescent and star',
    tone: 'claim',
    color: '#14213d',
    ornament: GOLD,
    ink: '#f7e7b7',
  },
  {
    id: 'eid-badge',
    group: 'seasonal',
    name: 'Eid Mubarak',
    en: 'EID MUBARAK',
    ar: 'عيد مبارك',
    description: 'Gold burst around a festive seal',
    tone: 'claim',
    color: '#0f5132',
    ornament: GOLD,
    ink: '#fdf3d7',
  },
  {
    id: 'name-lockup',
    group: 'seasonal',
    name: 'Bilingual name',
    en: '{name}',
    ar: '{nameAr}',
    description: 'Arabic product name over English',
    tone: 'claim',
    color: INK,
    ornament: GOLD,
    ink: INK,
    bilingualOnly: true,
  },
];

export const BADGE_GROUPS: ReadonlyArray<{
  id: BadgeDefinition['group'];
  title: string;
}> = [
  { id: 'claims', title: 'Retail claims' },
  { id: 'seasonal', title: 'Seasonal & bilingual' },
];

function isBadgeId(value: string): value is BadgeId {
  return BADGES.some((badge) => badge.id === value);
}

export function isBadgeLanguage(value: unknown): value is BadgeLanguage {
  return BADGE_LANGUAGES.some((language) => language.value === value);
}

export function getBadge(id: BadgeId): BadgeDefinition {
  return BADGES.find((badge) => badge.id === id) ?? BADGES[0]!;
}

export function badgeDragPayload(id: BadgeId, language: BadgeLanguage): string {
  return `${id}|${language}`;
}

export function parseBadgeDrag(value: string): { id: BadgeId; language: BadgeLanguage } | null {
  const [id, language, ...rest] = value.split('|');
  if (rest.length > 0 || !isBadgeId(id!) || !isBadgeLanguage(language)) {
    return null;
  }
  return { id, language };
}
