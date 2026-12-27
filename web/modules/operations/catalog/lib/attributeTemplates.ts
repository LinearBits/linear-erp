/**
 * Ready-made attribute value lists (linear-erp `ProductAttributeTemplates` /
 * `PredefinedAttributeValues`): colours, letter and number sizes, shoe and
 * kids' sizes. A template becomes a saved `ProductAttribute` with its values,
 * or one option of a variant run.
 */
interface AttributeTemplateValue {
  readonly value: string;
  /** A swatch for colour values (`#rrggbb`). */
  readonly color?: string | undefined;
}

export interface AttributeTemplate {
  readonly id: string;
  readonly name: string;
  /** `attribute_code` of the attribute it creates. */
  readonly code: string;
  readonly hint: string;
  readonly values: readonly AttributeTemplateValue[];
}

const plain = (...values: string[]) => values.map((value) => ({ value }));

export const ATTRIBUTE_TEMPLATES: readonly AttributeTemplate[] = [
  {
    id: 'color',
    name: 'Color',
    code: 'color',
    hint: 'Common garment and product colors, with swatches.',
    values: [
      { value: 'Black', color: '#111111' },
      { value: 'White', color: '#ffffff' },
      { value: 'Gray', color: '#8a8a8a' },
      { value: 'Navy', color: '#1f2a44' },
      { value: 'Blue', color: '#2563eb' },
      { value: 'Red', color: '#dc2626' },
      { value: 'Green', color: '#16a34a' },
      { value: 'Yellow', color: '#eab308' },
      { value: 'Pink', color: '#ec4899' },
      { value: 'Beige', color: '#d6c7a1' },
      { value: 'Brown', color: '#7c4a2d' },
    ],
  },
  {
    id: 'size_letters',
    name: 'Size',
    code: 'size',
    hint: 'Letter sizes for clothing.',
    values: plain('XS', 'S', 'M', 'L', 'XL', 'XXL'),
  },
  {
    id: 'size_numbers',
    name: 'Size (number)',
    code: 'size_number',
    hint: 'European number sizes for clothing.',
    values: plain('34', '36', '38', '40', '42', '44', '46', '48'),
  },
  {
    id: 'shoe_eu',
    name: 'Shoe size (EU)',
    code: 'shoe_size_eu',
    hint: 'European shoe sizes.',
    values: plain('36', '37', '38', '39', '40', '41', '42', '43', '44', '45', '46'),
  },
  {
    id: 'shoe_us',
    name: 'Shoe size (US)',
    code: 'shoe_size_us',
    hint: 'US shoe sizes, half sizes included.',
    values: plain('6', '6.5', '7', '7.5', '8', '8.5', '9', '9.5', '10', '10.5', '11', '12'),
  },
  {
    id: 'shoe_uk',
    name: 'Shoe size (UK)',
    code: 'shoe_size_uk',
    hint: 'UK shoe sizes.',
    values: plain('3', '4', '5', '6', '7', '8', '9', '10', '11', '12'),
  },
  {
    id: 'kids',
    name: "Kids' size",
    code: 'kids_size',
    hint: 'Baby and children’s ages.',
    values: plain(
      '0–3 m',
      '3–6 m',
      '6–12 m',
      '1–2 y',
      '2–3 y',
      '3–4 y',
      '4–5 y',
      '6–7 y',
      '8–9 y',
      '10–11 y',
    ),
  },
  {
    id: 'material',
    name: 'Material',
    code: 'material',
    hint: 'What it is made of.',
    values: plain('Cotton', 'Linen', 'Wool', 'Polyester', 'Leather', 'Wood', 'Metal', 'Glass'),
  },
  {
    id: 'pattern',
    name: 'Pattern',
    code: 'pattern',
    hint: 'Prints for clothes and home textiles.',
    values: plain('Plain', 'Striped', 'Checked', 'Floral', 'Dotted', 'Printed'),
  },
  {
    id: 'storage',
    name: 'Storage',
    code: 'storage',
    hint: 'Memory of phones, tablets and drives.',
    values: plain('64 GB', '128 GB', '256 GB', '512 GB', '1 TB', '2 TB'),
  },
  {
    id: 'volume',
    name: 'Bottle size',
    code: 'bottle_size',
    hint: 'Drinks, perfume and cleaning products.',
    values: plain('50 ml', '100 ml', '250 ml', '330 ml', '500 ml', '1 L', '1.5 L', '5 L'),
  },
  {
    id: 'weight',
    name: 'Pack weight',
    code: 'pack_weight',
    hint: 'Coffee, nuts, rice and other packed food.',
    values: plain('100 g', '250 g', '500 g', '1 kg', '2 kg', '5 kg'),
  },
  {
    id: 'flavor',
    name: 'Flavor',
    code: 'flavor',
    hint: 'Ice cream, drinks and snacks.',
    values: plain('Vanilla', 'Chocolate', 'Strawberry', 'Lemon', 'Mango', 'Caramel', 'Plain'),
  },
  {
    id: 'grind',
    name: 'Grind',
    code: 'grind',
    hint: 'How coffee is ground for the customer.',
    values: plain('Whole bean', 'Espresso', 'Filter', 'Turkish', 'French press'),
  },
  {
    id: 'ring_size',
    name: 'Ring size (EU)',
    code: 'ring_size_eu',
    hint: 'Inner size in millimeters.',
    values: plain('48', '50', '52', '54', '56', '58', '60', '62', '64'),
  },
  {
    id: 'trouser_length',
    name: 'Trouser length',
    code: 'trouser_length',
    hint: 'Leg length for trousers and jeans.',
    values: plain('Short', 'Regular', 'Long'),
  },
  {
    id: 'bed_size',
    name: 'Bed size',
    code: 'bed_size',
    hint: 'Sheets, covers and mattresses.',
    values: plain('Single', 'Twin', 'Double', 'Queen', 'King'),
  },
  {
    id: 'finish',
    name: 'Finish',
    code: 'finish',
    hint: 'Paint, handles, taps and furniture.',
    values: plain('Matte', 'Satin', 'Gloss', 'Brushed', 'Natural'),
  },
];

/** The `ProductAttribute` a template creates. */
export function templateAttribute(template: AttributeTemplate): Record<string, unknown> {
  return {
    attribute_name: template.name,
    attribute_code: template.code,
    attribute_type: 'select',
    use_in_variants: true,
    is_active: true,
    values: template.values.map((v, i) => ({
      value: v.value,
      display_order: i,
      ...(v.color ? { color: v.color } : {}),
    })),
  };
}
