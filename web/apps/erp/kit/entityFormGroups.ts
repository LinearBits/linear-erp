export type ErpSheetSize = 'md' | 'lg' | 'xl';

export interface ErpFormGroupSpec {
  readonly id: string;
  readonly label: string;
  readonly columns?: 1 | 2 | undefined;
  readonly fields: readonly string[];
}

export interface ErpEntityFormLayout {
  readonly size: ErpSheetSize;
  readonly tabs: readonly ErpFormGroupSpec[];
}

/** Field keys that always span full width inside a 2-column tabbed sheet. */
export const FULL_WIDTH_FIELD_KEYS: ReadonlySet<string> = new Set([
  'description',
  'short_description',
  'notes',
  'address',
  'terms',
  'tiers',
  'items',
  'rejection_reason',
  'close_reason',
  'cancel_reason',
  'cancellation_reason',
  'dispose_reason',
]);

/**
 * Explicit domain tab groupings for high-field ERP entities so editors open
 * wide with balanced, meaningful tabs instead of dumping 20+ optional fields
 * into a single "Additional" tab.
 */
export const ENTITY_FORM_LAYOUTS: Readonly<Record<string, ErpEntityFormLayout>> = {
  Product: {
    size: 'lg',
    tabs: [
      {
        id: 'basics',
        label: 'Basics',
        columns: 2,
        fields: [
          'name',
          'sku',
          'category_id',
          'brand_id',
          'product_type',
          'unit_of_measure',
          'barcode',
          'is_active',
          'description',
        ],
      },
      {
        id: 'pricing',
        label: 'Pricing & Tax',
        columns: 2,
        fields: ['price', 'cost_price', 'tax_category', 'tax_rate'],
      },
      {
        id: 'inventory',
        label: 'Inventory',
        columns: 2,
        fields: [
          'track_inventory',
          'track_serial_numbers',
          'track_batches',
          'allow_negative_stock',
          'reorder_level',
          'reorder_quantity',
          'max_stock_level',
          'supplier_id',
          'lead_time_days',
        ],
      },
      {
        id: 'pos',
        label: 'POS & Compliance',
        columns: 2,
        fields: [
          'available_in_pos',
          'requires_age_verification',
          'min_age',
          'item_code',
          'item_code_list',
        ],
      },
    ],
  },
  ProductVariant: {
    size: 'lg',
    tabs: [
      {
        id: 'basics',
        label: 'Basics',
        columns: 2,
        fields: ['name', 'sku', 'product_id', 'barcode', 'is_active', 'display_order'],
      },
      {
        id: 'pricing',
        label: 'Pricing & Tax',
        columns: 2,
        fields: ['pricing_mode', 'price', 'price_extra', 'cost_price', 'tax_category', 'tax_rate'],
      },
      {
        id: 'inventory',
        label: 'Inventory',
        columns: 2,
        fields: [
          'reorder_level',
          'track_inventory',
          'track_serial_numbers',
          'track_batches',
          'allow_negative_stock',
        ],
      },
    ],
  },
  Customer: {
    size: 'lg',
    tabs: [
      {
        id: 'identity',
        label: 'Identity',
        columns: 2,
        fields: ['full_name', 'customer_type', 'customer_group_id', 'status', 'notes'],
      },
      {
        id: 'contact',
        label: 'Contact & Address',
        columns: 2,
        fields: [
          'phone',
          'email',
          'shipping_city',
          'address',
          'postal_code',
          'country',
          'consent_marketing',
        ],
      },
      {
        id: 'billing',
        label: 'Billing & Tax',
        columns: 2,
        fields: [
          'allow_credit',
          'credit_limit',
          'price_list_id',
          'tax_id',
          'tax_exempt',
          'withholding_type_id',
        ],
      },
    ],
  },
  Vendor: {
    size: 'lg',
    tabs: [
      {
        id: 'identity',
        label: 'Identity',
        columns: 2,
        fields: ['name', 'vendor_code', 'contact_name', 'status', 'description'],
      },
      {
        id: 'contact',
        label: 'Contact & Address',
        columns: 2,
        fields: ['phone', 'email', 'city', 'country', 'address'],
      },
      {
        id: 'terms',
        label: 'Terms & Tax',
        columns: 2,
        fields: [
          'payment_terms',
          'currency',
          'tax_id',
          'tax_treatment',
          'withholding_type_id',
          'registration_number',
        ],
      },
      {
        id: 'banking',
        label: 'Banking',
        columns: 2,
        fields: ['bank_name', 'bank_account_number', 'iban', 'swift'],
      },
    ],
  },
  Company: {
    size: 'lg',
    tabs: [
      {
        id: 'identity',
        label: 'Identity',
        columns: 2,
        fields: ['name', 'legal_name', 'registration_number', 'logo_url', 'is_active'],
      },
      {
        id: 'locale',
        label: 'Locale & Tax',
        columns: 2,
        fields: [
          'currency',
          'timezone',
          'tax_id',
          'fiscal_year_start',
          'prices_include_tax',
          'fx_rate_max_age_days',
        ],
      },
      {
        id: 'contact',
        label: 'Contact & Address',
        columns: 2,
        fields: ['email', 'phone', 'website', 'city', 'state', 'postal_code', 'country', 'address'],
      },
    ],
  },
  Promotion: {
    size: 'lg',
    tabs: [
      {
        id: 'offer',
        label: 'Offer',
        columns: 2,
        fields: [
          'name',
          'promotion_type',
          'discount_value',
          'buy_quantity',
          'get_quantity',
          'tiers',
          'status',
          'description',
        ],
      },
      {
        id: 'rules',
        label: 'Rules & Limits',
        columns: 2,
        fields: [
          'applies_to',
          'min_order_amount',
          'max_discount_amount',
          'requires_coupon_code',
          'coupon_code',
          'max_uses',
          'max_uses_per_customer',
          'stackable',
          'priority',
        ],
      },
      {
        id: 'schedule',
        label: 'Schedule',
        columns: 2,
        fields: ['starts_at', 'ends_at'],
      },
    ],
  },
  FixedAsset: {
    size: 'lg',
    tabs: [
      {
        id: 'asset',
        label: 'Asset',
        columns: 2,
        fields: ['asset_code', 'name', 'category', 'cost_center_id', 'status'],
      },
      {
        id: 'valuation',
        label: 'Valuation & Life',
        columns: 2,
        fields: [
          'purchase_date',
          'purchase_cost',
          'useful_life_months',
          'depreciation_method',
          'source_invoice_id',
        ],
      },
      {
        id: 'disposal',
        label: 'Disposal',
        columns: 2,
        fields: ['disposed_at', 'disposal_proceeds', 'dispose_reason'],
      },
    ],
  },
  Appointment: {
    size: 'lg',
    tabs: [
      {
        id: 'booking',
        label: 'Booking',
        columns: 2,
        fields: ['name', 'customer_id', 'service_id', 'staff_id', 'price', 'status'],
      },
      {
        id: 'schedule',
        label: 'Schedule',
        columns: 2,
        fields: ['appointment_start', 'appointment_end', 'booked_online'],
      },
      {
        id: 'notes',
        label: 'Contact & Notes',
        columns: 2,
        fields: [
          'contact_phone',
          'invitee_email',
          'cancellation_status',
          'description',
          'cancellation_reason',
        ],
      },
    ],
  },
  Reservation: {
    size: 'lg',
    tabs: [
      {
        id: 'guest',
        label: 'Guest',
        columns: 2,
        fields: ['name', 'customer_id', 'party_size', 'contact_phone', 'contact_email', 'status'],
      },
      {
        id: 'schedule',
        label: 'Schedule & Table',
        columns: 2,
        fields: [
          'reservation_time',
          'turn_minutes',
          'table_layout_id',
          'deposit_status',
          'deposit_amount',
        ],
      },
      {
        id: 'notes',
        label: 'Notes',
        columns: 2,
        fields: ['description', 'cancellation_reason'],
      },
    ],
  },
  PurchaseOrder: {
    size: 'lg',
    tabs: [
      {
        id: 'order',
        label: 'Order',
        columns: 2,
        fields: ['order_number', 'supplier_id', 'warehouse_id', 'currency', 'status'],
      },
      {
        id: 'delivery',
        label: 'Delivery & Terms',
        columns: 2,
        fields: ['issued_at', 'expected_at', 'payment_terms'],
      },
      {
        id: 'notes',
        label: 'Notes',
        columns: 2,
        fields: ['notes', 'rejection_reason'],
      },
    ],
  },
  RmaRequest: {
    size: 'lg',
    tabs: [
      {
        id: 'request',
        label: 'Request',
        columns: 2,
        fields: [
          'request_number',
          'customer_id',
          'customer_name',
          'reason',
          'priority',
          'status',
          'description',
        ],
      },
      {
        id: 'resolution',
        label: 'Resolution',
        columns: 2,
        fields: ['invoice_id', 'sale_id', 'resolution', 'rejection_reason', 'close_reason'],
      },
    ],
  },
  CustomerSubscription: {
    size: 'lg',
    tabs: [
      {
        id: 'plan',
        label: 'Plan',
        columns: 2,
        fields: [
          'subscription_number',
          'customer_id',
          'customer_name',
          'plan_id',
          'plan_name',
          'status',
        ],
      },
      {
        id: 'billing',
        label: 'Billing',
        columns: 2,
        fields: ['billing_cycle', 'amount', 'currency', 'payment_terms', 'email_invoices'],
      },
      {
        id: 'lifecycle',
        label: 'Lifecycle',
        columns: 2,
        fields: [
          'started_at',
          'next_billing_date',
          'current_period_end',
          'cancelled_at',
          'cancel_reason',
          'description',
        ],
      },
    ],
  },
};
