export type QuickStartArt = 'shelf' | 'hangtag' | 'sale' | 'poster' | 'arabic' | 'list';

type QuickStartAccent = 'blue' | 'violet' | 'red' | 'amber' | 'green';

export interface QuickStart {
  id: string;
  title: string;
  description: string;
  sizeHint: string;
  page: 'templates' | 'editor';
  /** Query string handed to navigateTo, including the leading "?". */
  search: string;
  art: QuickStartArt;
  accent: QuickStartAccent;
}

export const QUICK_STARTS: readonly QuickStart[] = [
  {
    id: 'shelf',
    title: 'Shelf price tags',
    description: 'Rail tickets with price, unit price and barcode.',
    sizeHint: '38 × 25 to 210 × 39 mm',
    page: 'templates',
    search: '?filter=grocery',
    art: 'shelf',
    accent: 'blue',
  },
  {
    id: 'hangtag',
    title: 'Clothing hang tags',
    description: 'Punched tags with size runs and was prices.',
    sizeHint: '40 × 90 to 70 × 70 mm',
    page: 'templates',
    search: '?filter=clothing',
    art: 'hangtag',
    accent: 'violet',
  },
  {
    id: 'sale',
    title: 'Sale & promo signs',
    description: 'Bursts, percent banners and clearance cards.',
    sizeHint: 'A6 to A4 · 90 mm bursts',
    page: 'templates',
    search: '?filter=sale',
    art: 'sale',
    accent: 'red',
  },
  {
    id: 'poster',
    title: 'Ad posters',
    description: 'Campaign flyers and social posts with photos.',
    sizeHint: 'A5 to A3 · social sizes',
    page: 'templates',
    search: '?filter=ads',
    art: 'poster',
    accent: 'amber',
  },
  {
    id: 'arabic',
    title: 'Arabic campaigns',
    description: 'Right-to-left layouts for Ramadan, Eid and more.',
    sizeHint: 'RTL · Eastern numerals',
    page: 'templates',
    search: '?filter=arabic',
    art: 'arabic',
    accent: 'green',
  },
  {
    id: 'list',
    title: 'Tags from a product list',
    description: 'Paste or upload a CSV and get one tag per row.',
    sizeHint: 'CSV · spreadsheet paste',
    page: 'editor',
    search: '?open=import',
    art: 'list',
    accent: 'blue',
  },
];
