export type ProductField =
  | 'name'
  | 'nameAr'
  | 'price'
  | 'oldPrice'
  | 'packQty'
  | 'unit'
  | 'sku'
  | 'barcode'
  | 'category'
  | 'sizes'
  | 'brand'
  | 'origin'
  | 'note'
  | 'validFrom'
  | 'validUntil'
  | 'multiBuyQty'
  | 'multiBuyPrice'
  | 'multiBuyLabel'
  | 'copies';

export const PRODUCT_FIELDS: ReadonlyArray<{
  id: ProductField;
  label: string;
  required: boolean;
  hint: string;
}> = [
  {
    id: 'name',
    label: 'Name',
    required: true,
    hint: 'Product name shown on the label',
  },
  {
    id: 'nameAr',
    label: 'Arabic name',
    required: false,
    hint: 'Arabic product name',
  },
  {
    id: 'price',
    label: 'Price',
    required: true,
    hint: 'Selling price, e.g. 19.99',
  },
  {
    id: 'oldPrice',
    label: 'Was price',
    required: false,
    hint: 'Crossed-out price before the discount',
  },
  {
    id: 'packQty',
    label: 'Pack quantity',
    required: false,
    hint: 'Package content for the unit price, e.g. 500',
  },
  {
    id: 'unit',
    label: 'Unit',
    required: false,
    hint: 'kg, g, l, ml, pc, pack or m',
  },
  { id: 'sku', label: 'SKU', required: false, hint: 'Internal product code' },
  {
    id: 'barcode',
    label: 'Barcode',
    required: false,
    hint: 'EAN / UPC digits',
  },
  {
    id: 'category',
    label: 'Category',
    required: false,
    hint: 'Department or product group',
  },
  {
    id: 'sizes',
    label: 'Sizes',
    required: false,
    hint: 'Size run separated by /, e.g. S/M/L',
  },
  {
    id: 'brand',
    label: 'Brand',
    required: false,
    hint: 'Brand or manufacturer',
  },
  { id: 'origin', label: 'Origin', required: false, hint: 'Country of origin' },
  {
    id: 'note',
    label: 'Note',
    required: false,
    hint: 'Small print shown on the label',
  },
  {
    id: 'validFrom',
    label: 'Valid from',
    required: false,
    hint: 'Offer start date, e.g. 2026-09-12 or 12/09/2026',
  },
  {
    id: 'validUntil',
    label: 'Valid until',
    required: false,
    hint: 'Offer end date, e.g. 2026-09-18 or 18/09/2026',
  },
  {
    id: 'multiBuyQty',
    label: 'Multi-buy qty',
    required: false,
    hint: 'Units in the deal (2 or more), e.g. 2 for a 2-for-100 offer',
  },
  {
    id: 'multiBuyPrice',
    label: 'Multi-buy price',
    required: false,
    hint: 'Total deal price for those units, e.g. 100.00',
  },
  {
    id: 'multiBuyLabel',
    label: 'Deal headline',
    required: false,
    hint: 'Overrides the computed text, e.g. "Buy 1 Get 1 Free"',
  },
  {
    id: 'copies',
    label: 'Print copies',
    required: false,
    hint: 'Tags to print for this product, replacing the default, e.g. 3',
  },
];

export const SYNONYMS: Record<ProductField, string[]> = {
  name: [
    'name',
    'productname',
    'itemname',
    'product',
    'item',
    'title',
    'description',
    'اسم',
    'الاسم',
    'المنتج',
    'منتج',
    'الصنف',
    'صنف',
  ],
  nameAr: [
    'namear',
    'arname',
    'arabicname',
    'namearabic',
    'arabic',
    'الاسمالعربي',
    'اسمعربي',
    'الاسمبالعربية',
  ],
  price: ['price', 'newprice', 'saleprice', 'sellprice', 'sell', 'سعر', 'السعر', 'سعرالبيع'],
  oldPrice: [
    'oldprice',
    'wasprice',
    'was',
    'before',
    'rrp',
    'listprice',
    'original',
    'originalprice',
    'قبل',
    'السعرالقديم',
    'سعرقديم',
  ],
  packQty: [
    'packqty',
    'qty',
    'quantity',
    'weight',
    'netweight',
    'net',
    'وزن',
    'الوزن',
    'الكمية',
    'كمية',
  ],
  unit: ['unit', 'uom', 'وحدة', 'الوحدة'],
  sku: ['sku', 'code', 'ref', 'itemcode', 'كود', 'الكود'],
  barcode: ['barcode', 'ean', 'upc', 'gtin', 'ean13', 'باركود', 'الباركود'],
  category: ['category', 'dept', 'department', 'group', 'فئة', 'الفئة', 'القسم', 'قسم'],
  sizes: ['sizes', 'sizerun', 'size', 'المقاسات', 'مقاسات', 'مقاس'],
  brand: ['brand', 'ماركة', 'الماركة'],
  origin: ['origin', 'country', 'بلد', 'البلد', 'المنشأ', 'بلدالمنشأ'],
  note: ['note', 'notes', 'ملاحظة', 'ملاحظات'],
  validFrom: [
    'validfrom',
    'startdate',
    'offerstart',
    'منتاريخ',
    'صالحمن',
    'تاريخالبدء',
    'بدايةالعرض',
    'يبدأ',
  ],
  validUntil: [
    'validuntil',
    'expiry',
    'enddate',
    'offerend',
    'until',
    'حتى',
    'صالححتى',
    'إلىتاريخ',
    'حتىتاريخ',
    'تاريخالانتهاء',
    'نهايةالعرض',
  ],
  multiBuyQty: [
    'multibuyqty',
    'multibuyquantity',
    'dealqty',
    'dealquantity',
    'offerqty',
    'الكميةالعرض',
    'كميةالعرض',
  ],
  multiBuyPrice: ['multibuyprice', 'dealprice', 'offerprice', 'سعرالعرض', 'سعرالعروض'],
  multiBuyLabel: ['multibuylabel', 'dealheadline', 'deallabel', 'offerlabel', 'عنوانالعرض'],
  copies: [
    'copies',
    'printcopies',
    'printqty',
    'printquantity',
    'qtytoprint',
    'quantitytoprint',
    'copiestoprint',
    'labelstoprint',
    'tagstoprint',
    'copiesperproduct',
    'facings',
    'عددالنسخ',
    'نسخ',
    'النسخ',
    'كميةالطباعة',
    'عددالملصقات',
    'labels',
  ],
};

export const SAMPLE_CSV = `Name,Arabic Name,Price,Was Price,Qty,Unit,Barcode,Category,Sizes,Brand,Origin
Basmati Rice 5kg,أرز بسمتي,289.95,325.00,5,kg,6221031234569,Grocery,,Golden Field,India
Sunflower Oil 1.5L,زيت عباد الشمس,164.99,180.00,1.5,l,6221032345677,Grocery,,Crystal,Egypt
White Cheese 500g,جبنة بيضاء,95.00,,500,g,6221033456785,Dairy,,Domty,Egypt
Whole Milk 1L,حليب كامل الدسم,38.50,42.00,1,l,6221034567893,Dairy,,Juhayna,Egypt
Eggs Tray of 30,طبق بيض ٣٠ بيضة,155.00,,30,pc,6221035678901,Grocery,,,Egypt
Instant Coffee 200g,قهوة سريعة التحضير,210.00,245.00,200,g,6221036789019,Beverages,,Nescafe,
Men Cotton T-Shirt,تيشيرت رجالي قطن,349.00,499.00,,,6291041500213,Clothing,S/M/L/XL,Town Team,Egypt
Women Denim Jeans,بنطلون جينز نسائي,799.00,999.00,,,6291042600318,Clothing,36/38/40/42,Ravin,Egypt
Kids Hoodie,هودي أطفال,459.00,,,,6291043700413,Clothing,4/6/8/10,Andora,Egypt
Sports Socks 3-Pack,شرابات رياضية,120.00,150.00,3,pack,6291044800518,Clothing,,,
Leather Belt,حزام جلد طبيعي,275.00,,,,6291045900613,Accessories,,,Egypt
Summer Dress,فستان صيفي,650.00,850.00,,,6291046000718,Clothing,S/M/L,Mobaco,Egypt
`;
