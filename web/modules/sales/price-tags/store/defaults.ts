import type {
  LabelData,
  LabelNodeShape,
  Product,
  ProjectDoc,
  ProjectMeta,
  ProjectSettings,
  SheetConfig,
} from '../lib/types';
import { makeId } from '../lib/elementFactory';

export const DEFAULT_SETTINGS: ProjectSettings = {
  currency: 'EGP',
  locale: 'en-EG',
  showUnitPrice: true,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
  storeName: '',
  brandColors: {
    primary: '#0b57d0',
    secondary: '#172033',
    accent: '#ef4444',
  },
};

export const DEFAULT_SHEET: SheetConfig = {
  pageSizeId: 'A4',
  orientation: 'portrait',
  presetId: null,
  marginMm: { top: 10, right: 8, bottom: 10, left: 8 },
  gutterMm: { x: 3, y: 3 },
  cropMarks: false,
  cutLines: true,
  bleedMm: 0,
  centerOnPage: true,
  copiesPerProduct: 1,
  startSlot: 0,
  printOffsetMm: { x: 0, y: 0 },
};

export function makeMeta(name: string): ProjectMeta {
  const now = new Date().toISOString();
  return {
    id: makeId('proj'),
    name,
    schemaVersion: 1,
    createdAt: now,
    updatedAt: now,
  };
}

export function emptyDoc(name = 'Untitled retail campaign'): ProjectDoc {
  return {
    meta: makeMeta(name),
    nodes: [],
    products: {},
    productOrder: [],
    sheet: { ...DEFAULT_SHEET },
    settings: { ...DEFAULT_SETTINGS },
  };
}

export function makeLabelNode(data: LabelData, position: { x: number; y: number }): LabelNodeShape {
  return { id: makeId('label'), type: 'label', position, data };
}

const GROCERY_SAMPLES: Array<Omit<Product, 'id'>> = [
  {
    name: 'Basmati Rice 1kg',
    nameAr: 'أرز بسمتي ١ كجم',
    price: 8999,
    oldPrice: 10999,
    packQty: 1,
    unit: 'kg',
    barcode: '6221031492105',
    category: 'Pantry',
    brand: 'Sunrise',
  },
  {
    name: 'Extra Virgin Olive Oil 500ml',
    nameAr: 'زيت زيتون بكر ممتاز ٥٠٠ مل',
    price: 24900,
    packQty: 500,
    unit: 'ml',
    barcode: '6224000112349',
    category: 'Pantry',
  },
  {
    name: 'White Cheese 500g',
    nameAr: 'جبنة بيضاء ٥٠٠ جم',
    price: 6450,
    oldPrice: 7500,
    packQty: 500,
    unit: 'g',
    barcode: '6223001234562',
    category: 'Dairy',
  },
  {
    name: 'Fresh Orange Juice 1L',
    nameAr: 'عصير برتقال طازج ١ لتر',
    price: 4500,
    packQty: 1,
    unit: 'l',
    barcode: '6224008765431',
    category: 'Beverages',
  },
  {
    name: 'Roasted Coffee 250g',
    nameAr: 'قهوة محمصة ٢٥٠ جم',
    price: 18500,
    oldPrice: 21000,
    packQty: 250,
    unit: 'g',
    barcode: '6221155334459',
    category: 'Beverages',
    note: 'Limit 4 per customer',
  },
  {
    name: 'Brown Eggs, 10 pack',
    nameAr: 'بيض بلدي ١٠ قطع',
    price: 7200,
    packQty: 10,
    unit: 'pc',
    barcode: '6223399887760',
    category: 'Dairy',
  },
];

const CLOTHING_SAMPLES: Array<Omit<Product, 'id'>> = [
  {
    name: 'Classic Cotton T-Shirt',
    nameAr: 'تي شيرت قطن كلاسيك',
    price: 34900,
    oldPrice: 49900,
    sku: 'TS-1042',
    barcode: '2000000010427',
    category: 'Men',
    sizes: ['S', 'M', 'L', 'XL', 'XXL'],
    brand: 'Linea',
  },
  {
    name: 'Slim Fit Jeans',
    nameAr: 'جينز سليم فيت',
    price: 79900,
    oldPrice: 99900,
    sku: 'JN-2210',
    barcode: '2000000022109',
    category: 'Men',
    sizes: ['30', '32', '34', '36'],
    brand: 'Linea',
  },
  {
    name: 'Summer Floral Dress',
    nameAr: 'فستان صيفي مشجر',
    price: 64900,
    sku: 'DR-3305',
    barcode: '2000000033051',
    category: 'Women',
    sizes: ['S', 'M', 'L'],
  },
  {
    name: 'Kids Hoodie',
    nameAr: 'هودي أطفال',
    price: 39900,
    oldPrice: 45900,
    sku: 'KH-4408',
    barcode: '2000000044088',
    category: 'Kids',
    sizes: ['4Y', '6Y', '8Y', '10Y'],
  },
];

export function sampleProducts(): Product[] {
  return [...GROCERY_SAMPLES, ...CLOTHING_SAMPLES].map((product) => ({
    ...product,
    id: makeId('prod'),
  }));
}

export function withSampleProducts(doc: ProjectDoc): ProjectDoc {
  const products = sampleProducts();
  return {
    ...doc,
    products: Object.fromEntries(products.map((product) => [product.id, product])),
    productOrder: products.map((product) => product.id),
  };
}
