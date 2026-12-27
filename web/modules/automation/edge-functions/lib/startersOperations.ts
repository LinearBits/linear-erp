import type { StarterDefinition } from './starterTypes';

/** Stock, reshaping data and checks. */
export const OPERATIONS_STARTERS: readonly StarterDefinition[] = [
  {
    label: 'Reorder quantity',
    name: 'reorder-quantity',
    category: 'stock',
    description: 'Suggests how many to order from how fast an item sells.',
    steps: [
      'Works out how much stock covers the days you choose.',
      'Takes off what you have and what is already on the way.',
      'Rounds up to full packs.',
    ],
    settings: [
      {
        key: 'cover_days',
        property: 'coverDays',
        label: 'Days of stock to keep',
        type: 'number',
        defaultValue: '30',
      },
      {
        key: 'delivery_days',
        property: 'deliveryDays',
        label: 'Days the supplier takes',
        type: 'number',
        defaultValue: '7',
      },
      {
        key: 'safety_days',
        property: 'safetyDays',
        label: 'Extra days to be safe',
        type: 'number',
        defaultValue: '3',
      },
    ],
    handler: `function handle(input) {
  const perDay = Math.max(0, Number(input.sold_per_day || 0));
  const available = Number(input.on_hand || 0) + Number(input.on_order || 0);
  const pack = Math.max(1, Math.floor(Number(input.pack_size || 1)));
  const reorderAt = Math.ceil(perDay * (settings.deliveryDays + settings.safetyDays));
  const target = perDay * (settings.coverDays + settings.deliveryDays + settings.safetyDays);
  const needed = available <= reorderAt ? Math.max(0, target - available) : 0;
  return { orderNow: needed > 0, quantity: Math.ceil(needed / pack) * pack, reorderAt };
}`,
    sample: { on_hand: 18, on_order: 0, sold_per_day: 2.5, pack_size: 12 },
    result: { orderNow: true, quantity: 84, reorderAt: 25 },
  },
  {
    label: 'Low stock message',
    name: 'low-stock-message',
    category: 'stock',
    description: 'Writes a short message listing the items that are running out.',
    steps: [
      'Keeps the items at or under their reorder point.',
      'Puts the emptiest first.',
      'Writes one line for each, up to the number you choose.',
    ],
    settings: [
      {
        key: 'greeting',
        property: 'greeting',
        label: 'First line',
        type: 'text',
        defaultValue: 'These items are running low:',
        placeholder: 'Good morning. Please reorder:',
      },
      {
        key: 'most_lines',
        property: 'mostLines',
        label: 'Most items to list',
        type: 'number',
        defaultValue: '10',
      },
    ],
    handler: `function handle(input) {
  const items = (Array.isArray(input.items) ? input.items : [])
    .filter((i) => Number(i.on_hand || 0) <= Number(i.reorder_point || 0))
    .sort((a, b) => Number(a.on_hand || 0) - Number(b.on_hand || 0));
  if (items.length === 0) return { count: 0, message: "" };
  const lines = items.slice(0, settings.mostLines).map((i) => "- " + i.name + ": " + Number(i.on_hand || 0) + " left");
  const more = items.length - lines.length;
  if (more > 0) lines.push("and " + more + " more");
  return { count: items.length, message: [settings.greeting].concat(lines).join("\\n") };
}`,
    sample: {
      items: [
        { name: 'Printer paper', on_hand: 4, reorder_point: 10 },
        { name: 'Black toner', on_hand: 0, reorder_point: 2 },
        { name: 'Envelopes', on_hand: 90, reorder_point: 20 },
      ],
    },
    result: {
      count: 2,
      message: 'These items are running low:\n- Black toner: 0 left\n- Printer paper: 4 left',
    },
  },
  {
    label: 'Order for another system',
    name: 'format-order-webhook',
    category: 'data',
    description: 'Reshapes an order into the few fields another system expects.',
    steps: [
      'Reads the order number, total and items.',
      'Counts the items.',
      'Returns them under the names the other system uses.',
    ],
    settings: [
      {
        key: 'event_name',
        property: 'eventName',
        label: 'Event name to send',
        type: 'text',
        defaultValue: 'order.synced',
        placeholder: 'order.synced',
      },
    ],
    handler: `function handle(input) {
  return {
    event: settings.eventName,
    reference: String(input.order_number || "UNKNOWN"),
    total: Number(input.total || 0),
    itemCount: Array.isArray(input.items) ? input.items.length : 0,
  };
}`,
    sample: { order_number: 'SO-1042', total: 420, items: [{ sku: 'A1' }] },
    result: { event: 'order.synced', reference: 'SO-1042', total: 420, itemCount: 1 },
  },
  {
    label: 'Order lines as CSV',
    name: 'order-lines-csv',
    category: 'data',
    description: 'Turns order lines into CSV text for a spreadsheet or an email.',
    steps: [
      'Writes one row for each line: SKU, name, quantity and price.',
      'Quotes text that holds the separator, quotes or line breaks.',
      'Marks text that a spreadsheet could read as a formula, so it stays text.',
    ],
    settings: [
      {
        key: 'separator',
        property: 'separator',
        label: 'Separator',
        type: 'choice',
        defaultValue: ',',
        options: [
          { value: ',', label: 'Comma' },
          { value: ';', label: 'Semicolon' },
        ],
        help: 'Spreadsheets in some countries expect a semicolon.',
      },
      {
        key: 'with_header',
        property: 'withHeader',
        label: 'Start with a row of column names',
        type: 'toggle',
        defaultValue: 'true',
      },
    ],
    handler: `function cell(value) {
  let text = String(value === undefined || value === null ? "" : value);
  if (typeof value === "string" && /^[=+@\\t\\r-]/.test(text)) text = "'" + text;
  return text.indexOf(settings.separator) >= 0 || /["\\n\\r]/.test(text)
    ? '"' + text.replace(/"/g, '""') + '"'
    : text;
}

function handle(input) {
  const items = Array.isArray(input.items) ? input.items : [];
  const rows = items.map((i) => [i.sku, i.name, i.quantity, i.price].map(cell).join(settings.separator));
  if (settings.withHeader) rows.unshift(["SKU", "Name", "Quantity", "Price"].join(settings.separator));
  return { rows: items.length, csv: rows.join("\\r\\n") };
}`,
    sample: {
      items: [
        { sku: 'A1', name: 'Mug, blue', quantity: 2, price: 9.5 },
        { sku: 'B7', name: 'Tea towel', quantity: 1, price: 6 },
      ],
    },
    result: {
      rows: 2,
      csv: 'SKU,Name,Quantity,Price\r\nA1,"Mug, blue",2,9.5\r\nB7,Tea towel,1,6',
    },
  },
  {
    label: 'Budget check',
    name: 'validate-po-budget',
    category: 'checks',
    description: 'Says whether a purchase order fits a spending limit, and by how much it is over.',
    steps: [
      'Reads the order total.',
      'Compares it with the limit sent in, or with yours when none is sent.',
      'Returns yes or no. It does not approve the order.',
    ],
    settings: [
      {
        key: 'usual_limit',
        property: 'usualLimit',
        label: 'Usual limit',
        type: 'money',
        defaultValue: '5000',
        help: 'Used when the input has no limit.',
      },
    ],
    handler: `function handle(input) {
  const total = Number(input.total || 0);
  const limit = Number(input.limit || settings.usualLimit);
  return { approved: total <= limit, overBy: Math.max(0, total - limit) };
}`,
    sample: { total: 6200, limit: 5000 },
    result: { approved: false, overBy: 1200 },
  },
  {
    label: 'Opening hours check',
    name: 'opening-hours-check',
    category: 'checks',
    description:
      'Says whether a time falls inside your opening hours, to decide what happens next.',
    steps: [
      'Reads a weekday and a 24-hour time.',
      'Says no on your closed day.',
      'Otherwise compares the time with your opening and closing times.',
    ],
    settings: [
      {
        key: 'opens',
        property: 'opens',
        label: 'Opens at',
        type: 'time',
        defaultValue: '09:00',
      },
      {
        key: 'closes',
        property: 'closes',
        label: 'Closes at',
        type: 'time',
        defaultValue: '18:00',
        help: 'A time earlier than opening means after midnight.',
      },
      {
        key: 'closed_day',
        property: 'closedDay',
        label: 'Closed on',
        type: 'choice',
        defaultValue: 'sunday',
        options: [
          { value: 'none', label: 'Open every day' },
          { value: 'monday', label: 'Monday' },
          { value: 'tuesday', label: 'Tuesday' },
          { value: 'wednesday', label: 'Wednesday' },
          { value: 'thursday', label: 'Thursday' },
          { value: 'friday', label: 'Friday' },
          { value: 'saturday', label: 'Saturday' },
          { value: 'sunday', label: 'Sunday' },
        ],
      },
    ],
    handler: `function minutes(time) {
  const parts = String(time || "").split(":");
  return Number(parts[0]) * 60 + Number(parts[1] || 0);
}

function handle(input) {
  const now = minutes(input.time);
  const opens = minutes(settings.opens);
  const closes = minutes(settings.closes);
  if (String(input.weekday || "").toLowerCase() === settings.closedDay) {
    return { open: false, reason: "Closed all day" };
  }
  const open = closes > opens ? now >= opens && now < closes : now >= opens || now < closes;
  return { open, reason: open ? "Inside opening hours" : "Outside opening hours" };
}`,
    sample: { weekday: 'Friday', time: '19:30' },
    result: { open: false, reason: 'Outside opening hours' },
  },
];
