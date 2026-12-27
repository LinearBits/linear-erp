/**
 * What a document template can read, as the server's preview fills it
 * (`backend/erp/internal/modules/templates/service/documents.go`
 * `sampleDocument`), the helpers and built-in partials the engine registers
 * (`internal/pkg/templateengine`), and a check for references the data does
 * not have, so a typo shows before the layout prints blank.
 */

export interface SampleField {
  readonly key: string;
  readonly example: string;
}

export interface SampleGroup {
  readonly root: 'company' | 'document' | 'party' | 'lines';
  readonly label: string;
  /** Lines are a list: their fields are read inside `{{#each lines}}`. */
  readonly list: boolean;
  readonly fields: readonly SampleField[];
}

export const SAMPLE_GROUPS: readonly SampleGroup[] = [
  {
    root: 'company',
    label: 'Your company',
    list: false,
    fields: [
      { key: 'name', example: 'Sample Company' },
      { key: 'legal_name', example: 'Sample Company LLC' },
      { key: 'address', example: '12 Market Street' },
      { key: 'city', example: 'Cairo' },
      { key: 'phone', example: '+20 2 1234 5678' },
      { key: 'email', example: 'billing@example.com' },
      { key: 'tax_id', example: '123-456-789' },
      { key: 'currency', example: 'EGP' },
    ],
  },
  {
    root: 'document',
    label: 'The document',
    list: false,
    fields: [
      { key: 'title', example: 'Invoice' },
      { key: 'number', example: 'DOC-0001' },
      { key: 'date', example: '2026-09-01' },
      { key: 'due_date', example: '2026-09-30' },
      { key: 'currency', example: 'EGP' },
      { key: 'status', example: 'sent' },
      { key: 'party_label', example: 'Bill to' },
      { key: 'due_label', example: 'Due' },
      { key: 'subtotal', example: '1250' },
      { key: 'discount', example: '50' },
      { key: 'tax', example: '168' },
      { key: 'total', example: '1368' },
      { key: 'amount_paid', example: '0' },
      { key: 'balance_due', example: '1368' },
      { key: 'payment_terms', example: 'Net 30' },
      { key: 'notes', example: 'Thank you for your business.' },
    ],
  },
  {
    root: 'party',
    label: 'Customer or supplier',
    list: false,
    fields: [
      { key: 'name', example: 'Sample Customer' },
      { key: 'email', example: 'customer@example.com' },
      { key: 'address', example: '5 Nile Road, Giza' },
    ],
  },
  {
    root: 'lines',
    label: 'Each line',
    list: true,
    fields: [
      { key: 'name', example: 'Basmati rice 5 kg' },
      { key: 'sku', example: 'RICE-5' },
      { key: 'quantity', example: '10' },
      { key: 'unit', example: 'bag' },
      { key: 'unit_price', example: '100' },
      { key: 'discount', example: '50' },
      { key: 'tax', example: '133' },
      { key: 'amount', example: '950' },
    ],
  },
];

/** The token a field inserts: `{{document.total}}`, or `{{name}}` for a line field. */
export function fieldToken(group: SampleGroup, field: SampleField): string {
  return group.list ? `{{${field.key}}}` : `{{${group.root}.${field.key}}}`;
}

export const BUILTIN_PARTIALS = [
  'company_header',
  'company_footer',
  'party_address',
  'delivery_address',
  'line_items_table',
  'document_totals',
  'document_styles',
] as const;

const HELPERS = [
  'barcode',
  'code128',
  'default',
  'formatCurrency',
  'formatDate',
  'ifEq',
  'ifGt',
  'ifGte',
  'ifLt',
  'lineNumber',
  'lower',
  'qrcode',
  'receiptMoney',
  'repeat',
  'truncate',
  'upper',
] as const;

/** Ready-made pieces for the designer's insert menu. */
export const SNIPPETS: readonly { readonly label: string; readonly code: string }[] = [
  { label: 'Total with currency', code: '{{formatCurrency document.total document.currency}}' },
  { label: 'Date, long', code: '{{formatDate document.date "long"}}' },
  {
    label: 'Line loop',
    code: '{{#each lines}}\n  <tr><td>{{lineNumber @index}}</td><td>{{name}}</td><td>{{quantity}}</td><td>{{formatCurrency amount ../document.currency}}</td></tr>\n{{/each}}',
  },
  { label: 'Only if paid', code: '{{#if document.amount_paid}}…{{/if}}' },
  ...BUILTIN_PARTIALS.map((name) => ({ label: `Partial: ${name}`, code: `{{> ${name}}}` })),
];

// Fields real documents carry (`templates/service/documents.go`) that the sample document leaves out.
const UNSAMPLED: Readonly<Record<string, readonly string[]>> = {
  company: ['country', 'website', 'registration_number', 'logo_url'],
  document: ['reference', 'terms', 'footer', 'delivery_address'],
  party: ['phone', 'tax_id', 'registration_number', 'city', 'country'],
};

const KNOWN: ReadonlyMap<string, ReadonlySet<string>> = new Map(
  SAMPLE_GROUPS.filter((g) => !g.list).map((g) => [
    g.root,
    new Set([...g.fields.map((f) => f.key), ...(UNSAMPLED[g.root] ?? [])]),
  ]),
);

const LINE_FIELDS: ReadonlySet<string> = new Set(
  SAMPLE_GROUPS.find((g) => g.list)!.fields.map((f) => f.key),
);

export interface TemplateProblem {
  readonly token: string;
  readonly message: string;
}

const PATH = /^(?:\.\.\/)*(?:this\.)?[A-Za-z_][\w]*(?:\.[A-Za-z_][\w]*)*$/;

/** Words of a mustache expression, quoted strings dropped. */
function words(expression: string): string[] {
  return expression
    .replace(/"[^"]*"|'[^']*'/g, ' ')
    .split(/\s+/)
    .map((w) => w.replace(/[()]/g, ''))
    .filter(Boolean);
}

/**
 * References the sample document does not have (`{{document.totl}}`,
 * `{{customer.name}}`), and partials no one defined. Bare names inside a
 * block (`{{name}}` in `{{#each lines}}`) are checked against the line fields
 * only when they cannot be a helper or a block keyword.
 */
export function templateProblems(
  content: string,
  partials: readonly string[] = [],
): TemplateProblem[] {
  const problems: TemplateProblem[] = [];
  const seen = new Set<string>();
  const knownPartials = new Set<string>([...BUILTIN_PARTIALS, ...partials]);
  const helpers = new Set<string>(HELPERS);
  const keywords = new Set(['if', 'unless', 'each', 'with', 'else', 'lookup', 'log', 'this']);
  const add = (token: string, message: string) => {
    if (seen.has(token)) return;
    seen.add(token);
    problems.push({ token, message });
  };
  for (const match of content.matchAll(/\{\{\{?~?\s*([^}]*?)\s*~?\}?\}\}/g)) {
    const body = match[1] ?? '';
    if (!body || body.startsWith('!') || body.startsWith('/') || body === 'else') continue;
    if (body.startsWith('>')) {
      const name = body.slice(1).trim().split(/\s+/)[0] ?? '';
      if (name && !knownPartials.has(name)) add(`{{> ${name}}}`, `No partial is called “${name}”.`);
      continue;
    }
    const expression = body.replace(/^[#^&]/, '').trim();
    for (const word of words(expression)) {
      if (word.startsWith('@') || helpers.has(word) || keywords.has(word) || !PATH.test(word))
        continue;
      const path = word.replace(/^(?:\.\.\/)+/, '').replace(/^this\./, '');
      const [root = '', key, ...rest] = path.split('.');
      if (key === undefined) {
        if (root === 'lines' || KNOWN.has(root) || LINE_FIELDS.has(root)) continue;
        if (/^[a-z_]+$/.test(root) && !/^(true|false|null)$/.test(root))
          add(`{{${word}}}`, `“${root}” is not in the document data.`);
        continue;
      }
      const fields = KNOWN.get(root);
      if (!fields) {
        add(
          `{{${word}}}`,
          `“${root}” is not in the document data. Use company, document, party or lines.`,
        );
      } else if (!fields.has(key) || rest.length > 0) {
        add(`{{${word}}}`, `${root} has no “${[key, ...rest].join('.')}”.`);
      }
    }
  }
  return problems;
}

/** Replace the textarea selection with `token`; returns the new text and caret. */
export function insertAt(
  text: string,
  start: number,
  end: number,
  token: string,
): { readonly text: string; readonly caret: number } {
  const a = Math.max(0, Math.min(start, text.length));
  const b = Math.max(a, Math.min(end, text.length));
  return { text: text.slice(0, a) + token + text.slice(b), caret: a + token.length };
}
