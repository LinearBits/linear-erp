import type { StarterDefinition } from './starterTypes';

const MONEY_HELPER = `const money = (n) => Math.round((n + Number.EPSILON) * 100) / 100;`;

/** Pricing, customers and money. */
export const SELLING_STARTERS: readonly StarterDefinition[] = [
  {
    label: 'Discount by amount',
    name: 'custom-tier-pricing',
    category: 'pricing',
    description: 'Gives a bigger discount the more an order is worth.',
    steps: [
      'Reads the order amount.',
      'Picks the highest discount level the amount reaches.',
      'Returns the discount and the amount after it.',
    ],
    settings: [
      {
        key: 'first_from',
        property: 'firstFrom',
        label: 'First level starts at',
        type: 'money',
        defaultValue: '250',
      },
      {
        key: 'first_percent',
        property: 'firstPercent',
        label: 'First level discount',
        type: 'percent',
        defaultValue: '5',
      },
      {
        key: 'second_from',
        property: 'secondFrom',
        label: 'Second level starts at',
        type: 'money',
        defaultValue: '1000',
      },
      {
        key: 'second_percent',
        property: 'secondPercent',
        label: 'Second level discount',
        type: 'percent',
        defaultValue: '12',
      },
    ],
    handler: `${MONEY_HELPER}

function handle(input) {
  const amount = Number(input.amount || 0);
  const percent =
    amount >= settings.secondFrom ? settings.secondPercent
    : amount >= settings.firstFrom ? settings.firstPercent
    : 0;
  return {
    amount,
    discountRate: percent / 100,
    netAmount: money(amount * (1 - percent / 100)),
  };
}`,
    sample: { amount: 1250 },
    result: { amount: 1250, discountRate: 0.12, netAmount: 1100 },
  },
  {
    label: 'Delivery fee',
    name: 'delivery-fee',
    category: 'pricing',
    description: 'Works out what to charge for delivery from the weight, distance and order total.',
    steps: [
      'Free when the order total reaches your free delivery amount.',
      'Otherwise the basic fee, plus a fee for each extra kilogram.',
      'Adds a percentage when the zone is "far".',
    ],
    settings: [
      {
        key: 'basic_fee',
        property: 'basicFee',
        label: 'Basic fee',
        type: 'money',
        defaultValue: '5',
      },
      {
        key: 'included_kg',
        property: 'includedKg',
        label: 'Weight included',
        type: 'number',
        defaultValue: '2',
        help: 'In kilograms.',
      },
      {
        key: 'per_extra_kg',
        property: 'perExtraKg',
        label: 'Fee for each extra kilogram',
        type: 'money',
        defaultValue: '1.5',
      },
      {
        key: 'far_percent',
        property: 'farPercent',
        label: 'Extra for far zones',
        type: 'percent',
        defaultValue: '40',
      },
      {
        key: 'free_from',
        property: 'freeFrom',
        label: 'Free delivery from',
        type: 'money',
        defaultValue: '100',
        help: 'Enter 0 to never deliver for free.',
      },
    ],
    handler: `${MONEY_HELPER}

function handle(input) {
  const total = Number(input.order_total || 0);
  const weight = Math.max(0, Number(input.weight_kg || 0));
  if (settings.freeFrom > 0 && total >= settings.freeFrom) {
    return { fee: 0, free: true, reason: "Order reaches the free delivery amount" };
  }
  const extraKg = Math.ceil(Math.max(0, weight - settings.includedKg));
  let fee = settings.basicFee + extraKg * settings.perExtraKg;
  if (input.zone === "far") fee = fee * (1 + settings.farPercent / 100);
  return { fee: money(fee), free: false, reason: extraKg + " kg over the included weight" };
}`,
    sample: { order_total: 60, weight_kg: 4.2, zone: 'far' },
    result: { fee: 13.3, free: false, reason: '3 kg over the included weight' },
  },
  {
    label: 'Loyalty points',
    name: 'loyalty-points',
    category: 'customers',
    description: 'Counts the points a purchase earns, with more in the birthday month.',
    steps: [
      'Skips purchases under the smallest amount that earns points.',
      'Counts points for each whole unit of money spent.',
      'Multiplies them when birthday_month is true.',
    ],
    settings: [
      {
        key: 'points_per_unit',
        property: 'pointsPerUnit',
        label: 'Points for each 1.00 spent',
        type: 'number',
        defaultValue: '1',
      },
      {
        key: 'smallest_amount',
        property: 'smallestAmount',
        label: 'Smallest purchase that earns points',
        type: 'money',
        defaultValue: '10',
      },
      {
        key: 'birthday_times',
        property: 'birthdayTimes',
        label: 'Birthday month multiplier',
        type: 'number',
        defaultValue: '2',
        help: '2 means double points. Enter 1 for no bonus.',
      },
    ],
    handler: `function handle(input) {
  const amount = Number(input.amount || 0);
  if (amount < settings.smallestAmount) return { points: 0, bonus: false };
  const bonus = input.birthday_month === true && settings.birthdayTimes > 1;
  const points = Math.floor(Math.floor(amount) * settings.pointsPerUnit * (bonus ? settings.birthdayTimes : 1));
  return { points, bonus };
}`,
    sample: { amount: 84.5, birthday_month: true },
    result: { points: 168, bonus: true },
  },
  {
    label: 'Clean contact details',
    name: 'clean-contact',
    category: 'customers',
    description: 'Tidies a name, email and phone number before you save them.',
    steps: [
      'Trims spaces and fixes capital letters in the name.',
      'Lowercases the email and checks its shape.',
      'Turns the phone number into international form.',
    ],
    settings: [
      {
        key: 'country_code',
        property: 'countryCode',
        label: 'Country calling code',
        type: 'text',
        defaultValue: '1',
        placeholder: '44',
        help: 'Added to numbers that do not start with +. Digits only.',
        pattern: { test: /^\d{1,3}$/, message: 'Enter 1 to 3 digits, such as 44.' },
      },
    ],
    handler: `function handle(input) {
  const name = String(input.name || "")
    .trim()
    .replace(/\\s+/g, " ")
    .split(" ")
    .map((word) => (word === word.toUpperCase() || word === word.toLowerCase()
      ? word.charAt(0).toUpperCase() + word.slice(1).toLowerCase()
      : word))
    .join(" ");
  const email = String(input.email || "").trim().toLowerCase();
  const typed = String(input.phone || "").trim();
  const digits = typed.replace(/\\D/g, "");
  const phone = !digits ? ""
    : typed.charAt(0) === "+" ? "+" + digits
    : "+" + settings.countryCode + digits.replace(/^0+/, "");
  return { name, email, emailLooksRight: /^[^\\s@]+@[^\\s@]+\\.[^\\s@]+$/.test(email), phone };
}`,
    sample: { name: '  dana   REYES ', email: ' Dana@Example.COM', phone: '(555) 010-0199' },
    result: {
      name: 'Dana Reyes',
      email: 'dana@example.com',
      emailLooksRight: true,
      phone: '+15550100199',
    },
  },
  {
    label: 'Late payment fee',
    name: 'late-payment-fee',
    category: 'money',
    description: 'Works out the fee on an overdue invoice. It does not charge it.',
    steps: [
      'Counts the days between the due date and today.',
      'Charges nothing inside the grace period.',
      'After that, adds a monthly percentage by the day, up to a limit.',
    ],
    settings: [
      {
        key: 'grace_days',
        property: 'graceDays',
        label: 'Grace period',
        type: 'number',
        defaultValue: '7',
        help: 'Days after the due date with no fee.',
      },
      {
        key: 'monthly_percent',
        property: 'monthlyPercent',
        label: 'Fee for each 30 days',
        type: 'percent',
        defaultValue: '1.5',
        options: ['0.5', '1', '1.5', '2', '3'].map((value) => ({ value, label: `${value}%` })),
      },
      {
        key: 'highest_percent',
        property: 'highestPercent',
        label: 'Highest fee',
        type: 'percent',
        defaultValue: '10',
        help: 'As a share of the unpaid balance.',
      },
    ],
    handler: `${MONEY_HELPER}
const day = (text) => Date.parse(String(text).slice(0, 10) + "T00:00:00Z") / 86400000;

function handle(input) {
  const balance = Math.max(0, Number(input.balance || 0));
  const today = input.today || new Date().toISOString();
  const daysLate = Math.max(0, Math.floor(day(today) - day(input.due_date)));
  if (!(daysLate > settings.graceDays)) return { daysLate: daysLate || 0, fee: 0, newBalance: money(balance) };
  const percent = Math.min(settings.highestPercent, (settings.monthlyPercent / 30) * daysLate);
  const fee = money((balance * percent) / 100);
  return { daysLate, fee, newBalance: money(balance + fee) };
}`,
    sample: { balance: 800, due_date: '2026-03-01', today: '2026-04-10' },
    result: { daysLate: 40, fee: 16, newBalance: 816 },
  },
  {
    label: 'Payment plan',
    name: 'payment-plan',
    category: 'money',
    description: 'Splits a total into a deposit and equal payments with dates.',
    steps: [
      'Takes the deposit off the total.',
      'Splits the rest evenly, with any odd cent in the last payment.',
      'Dates each payment from the start date, or from today when none is given.',
    ],
    settings: [
      {
        key: 'deposit_percent',
        property: 'depositPercent',
        label: 'Deposit',
        type: 'percent',
        defaultValue: '20',
      },
      {
        key: 'payment_count',
        property: 'paymentCount',
        label: 'Number of payments after the deposit',
        type: 'number',
        defaultValue: '3',
        pattern: { test: /^([1-9]|[1-5]\d|60)$/, message: 'Enter a whole number from 1 to 60.' },
      },
      {
        key: 'days_apart',
        property: 'daysApart',
        label: 'Days between payments',
        type: 'number',
        defaultValue: '30',
      },
    ],
    handler: `function handle(input) {
  const cents = Math.round(Number(input.total || 0) * 100);
  const deposit = Math.round((cents * settings.depositPercent) / 100);
  const each = Math.floor((cents - deposit) / settings.paymentCount);
  const start = Date.parse(String(input.start_date || new Date().toISOString()).slice(0, 10) + "T00:00:00Z");
  const payments = [];
  for (let i = 1; i <= settings.paymentCount; i += 1) {
    const last = i === settings.paymentCount;
    payments.push({
      due: new Date(start + i * settings.daysApart * 86400000).toISOString().slice(0, 10),
      amount: (last ? cents - deposit - each * (settings.paymentCount - 1) : each) / 100,
    });
  }
  return { deposit: deposit / 100, payments };
}`,
    sample: { total: 1000, start_date: '2026-06-01' },
    result: {
      deposit: 200,
      payments: [
        { due: '2026-07-01', amount: 266.66 },
        { due: '2026-07-31', amount: 266.66 },
        { due: '2026-08-30', amount: 266.68 },
      ],
    },
  },
  {
    label: 'Commission split',
    name: 'commission-split',
    category: 'money',
    description: 'Shares the commission on a sale between the people who made it.',
    steps: [
      'Works out the commission on the sale amount.',
      'Shares it by each person’s share, or evenly when no shares are given.',
      'Puts any odd cent with the first person, so the parts always add up.',
    ],
    settings: [
      {
        key: 'commission_percent',
        property: 'commissionPercent',
        label: 'Commission',
        type: 'percent',
        defaultValue: '4',
      },
    ],
    handler: `function handle(input) {
  const cents = Math.round((Number(input.amount || 0) * settings.commissionPercent));
  const sellers = Array.isArray(input.sellers) ? input.sellers : [];
  if (sellers.length === 0) return { commission: cents / 100, parts: [] };
  const given = sellers.reduce((sum, s) => sum + Math.max(0, Number(s.share || 0)), 0);
  const parts = sellers.map((s) => ({
    name: String(s.name || ""),
    cents: Math.floor(cents * (given > 0 ? Math.max(0, Number(s.share || 0)) / given : 1 / sellers.length)),
  }));
  parts[0].cents += cents - parts.reduce((sum, p) => sum + p.cents, 0);
  return { commission: cents / 100, parts: parts.map((p) => ({ name: p.name, amount: p.cents / 100 })) };
}`,
    sample: {
      amount: 1250,
      sellers: [
        { name: 'Sam', share: 2 },
        { name: 'Alex', share: 1 },
      ],
    },
    result: {
      commission: 50,
      parts: [
        { name: 'Sam', amount: 33.34 },
        { name: 'Alex', amount: 16.66 },
      ],
    },
  },
];
