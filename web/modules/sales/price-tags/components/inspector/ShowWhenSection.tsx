import { FilterIcon } from 'lucide-react';
import type { Product, ShowWhen } from '../../lib/types';
import {
  SHOW_WHEN_FIELDS,
  isShowWhenField,
  showWhenDescription,
  showWhenLabel,
  type ShowWhenKind,
} from '../../lib/visibility';
import { InspectorSection } from './controls';
import type { JSX } from 'react';

type ShowChoice = 'always' | ShowWhenKind;

const CHOICES: ReadonlyArray<{ value: ShowChoice; label: string }> = [
  { value: 'always', label: 'Always' },
  { value: 'onSale', label: 'Product is on sale' },
  { value: 'has', label: 'Product has…' },
  { value: 'lacks', label: 'Product lacks…' },
];

const MIXED = 'mixed';

/** The rule a choice produces, keeping the field when has/lacks swap. */
export function ruleForChoice(choice: ShowChoice, current: ShowWhen | null): ShowWhen | null {
  if (choice === 'always') return null;
  if (choice === 'onSale') return { when: 'onSale' };
  return { when: choice, field: current?.field ?? 'oldPrice' };
}

/** One shared rule, null for none, or "mixed" when the selection disagrees. */
export function commonShowWhen(
  rules: ReadonlyArray<ShowWhen | undefined>,
): ShowWhen | null | typeof MIXED {
  const first = rules[0] ?? null;
  const same = rules.every(
    (rule) => (rule?.when ?? null) === (first?.when ?? null) && rule?.field === first?.field,
  );
  return same ? first : MIXED;
}

export function ShowWhenBadge({ rule, off }: { rule: ShowWhen; off: boolean }): JSX.Element {
  const description = showWhenDescription(rule);
  return (
    <span
      className={`inspector-rule-badge${off ? ' is-off' : ''}`}
      title={off ? `Not printed for this product. ${description}` : description}
    >
      <FilterIcon size={9} strokeWidth={2.5} aria-hidden="true" />
      {showWhenLabel(rule)}
      <span className="sr-only">
        {off ? ', not printed for this product' : ', printed for this product'}
      </span>
    </span>
  );
}

export function ShowWhenSection({
  rules,
  product,
  offCount = 0,
  note: scopeNote,
  disabled,
  onChange,
}: {
  rules: ReadonlyArray<ShowWhen | undefined>;
  product: Product | null;
  /** How many of the selected elements the bound product drops. */
  offCount?: number | undefined;
  /** Which part of a selection a change reaches, e.g. locked ones are skipped. */
  note?: string | null | undefined;
  /** Every selected element is locked, so the rule cannot change. */
  disabled?: boolean | undefined;
  onChange(rule: ShowWhen | null): void;
}): JSX.Element {
  const common = commonShowWhen(rules);
  const mixed = common === MIXED;
  const rule = mixed ? null : common;
  const choice: ShowChoice | typeof MIXED = mixed ? MIXED : (rule?.when ?? 'always');
  const needsField = rule?.when === 'has' || rule?.when === 'lacks';
  const summary = mixed ? 'Mixed' : rule ? showWhenLabel(rule) : 'Always';

  const total = rules.length;
  const allOff = offCount > 0 && offCount >= total;
  const partlyOff =
    product && offCount > 0 && !allOff
      ? `${offCount} of ${total} not printed for ${product.name}.`
      : null;

  let note: string;
  if (mixed)
    note = [
      'The selected elements use different rules.',
      allOff && product ? `None are printed for ${product.name}.` : partlyOff,
    ]
      .filter(Boolean)
      .join(' ');
  else if (!rule) note = 'Prints on every product. Pick a rule to drop it where it does not apply.';
  else if (!product) note = `${showWhenDescription(rule)} Unlinked designs show every element.`;
  else if (allOff)
    note = `Not printed for ${product.name}. ${total > 1 ? 'They stay' : 'It stays'} ghosted on the canvas while you edit.`;
  else note = partlyOff ?? `Printed for ${product.name}.`;

  return (
    <InspectorSection id="show-when" title="Show only when…" summary={summary} defaultOpen={false}>
      {scopeNote ? <p className="inspector__note">{scopeNote}</p> : null}
      <div className="inspector-grid">
        <label className="field" style={needsField ? undefined : { gridColumn: '1 / -1' }}>
          <span>Show</span>
          <select
            value={choice}
            disabled={disabled}
            onChange={(event) => {
              const value = event.target.value;
              if (value === MIXED) return;
              onChange(ruleForChoice(value as ShowChoice, rule));
            }}
          >
            {mixed ? (
              <option value={MIXED} disabled>
                Mixed
              </option>
            ) : null}
            {CHOICES.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
        {needsField && rule ? (
          <label className="field">
            <span>Field</span>
            <select
              value={rule.field ?? 'oldPrice'}
              disabled={disabled}
              onChange={(event) => {
                const field = event.target.value;
                if (!isShowWhenField(field)) return;
                onChange({ when: rule.when, field });
              }}
            >
              {SHOW_WHEN_FIELDS.map((field) => (
                <option key={field.id} value={field.id}>
                  {field.label}
                </option>
              ))}
            </select>
          </label>
        ) : null}
      </div>
      <p className="inspector__note" aria-live="polite">
        {note}
      </p>
    </InspectorSection>
  );
}
