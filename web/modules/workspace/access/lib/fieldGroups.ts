/** What a role may do with a field: use it, only see it, or not see it at all. */
export type FieldAccess = 'shown' | 'read_only' | 'hidden';

export interface FieldRef {
  readonly resource: string;
  readonly field: string;
}

export interface FieldGroup {
  readonly id: string;
  readonly label: string;
  readonly hint: string;
  readonly fields: readonly FieldRef[];
}

const of = (resource: string, ...fields: readonly string[]): readonly FieldRef[] =>
  fields.map((field) => ({ resource, field }));

/** Fields a business usually keeps from some of its people, set together. */
export const FIELD_GROUPS: readonly FieldGroup[] = [
  {
    id: 'cost',
    label: 'What products cost',
    hint: 'Cost price, margin, supplier price lists and the value of stock. Purchase orders and supplier bills still show what was paid, so leave those out of the permissions too.',
    fields: [
      ...of('product', 'cost_price'),
      ...of('productvariant', 'cost_price', 'cost_extra'),
      ...of('pricehistory', 'old_cost_price', 'new_cost_price', 'old_margin', 'new_margin'),
      ...of('stockmovement', 'unit_cost', 'total_value'),
      ...of('landedcost', 'total_cost'),
      ...of('vendoritem', 'unit_price'),
    ],
  },
  {
    id: 'price',
    label: 'Selling prices',
    hint: 'The price, list price and lowest allowed price of products and variants.',
    fields: [
      ...of('product', 'price', 'msrp', 'min_price'),
      ...of('productvariant', 'price', 'price_extra'),
    ],
  },
  {
    id: 'customer_contact',
    label: 'How to reach customers',
    hint: 'Phone numbers, email and addresses, also on invoices and receipts.',
    fields: [
      ...of('customer', 'phone', 'mobile', 'other_mobile', 'whatsapp', 'email', 'address'),
      ...of('customer', 'address_line_2', 'billing_address', 'shipping_address'),
      ...of('customerenquiry', 'phone', 'email'),
      ...of('invoice', 'customer_phone', 'customer_email', 'customer_address'),
      ...of('receipt', 'customer_phone', 'customer_email'),
    ],
  },
  {
    id: 'customer_credit',
    label: 'Customer credit and balances',
    hint: 'Credit limit, what they owe, store credit and how much they have bought.',
    fields: of(
      'customer',
      'credit_limit',
      'account_balance',
      'store_credit_balance',
      'total_purchases',
      'average_order_value',
    ),
  },
  {
    id: 'supplier',
    label: 'Supplier balance and terms',
    hint: 'What you owe a supplier and how long you have to pay.',
    fields: of('vendor', 'current_balance', 'payment_terms'),
  },
  {
    id: 'employee',
    label: "Employees' personal details",
    hint: 'Home address, personal email, date of birth and emergency contact. Pay has its own permission.',
    fields: of(
      'employee',
      'address',
      'phone',
      'mobile',
      'personal_email',
      'date_of_birth',
      'emergency_contact_name',
      'emergency_contact_phone',
    ),
  },
];
