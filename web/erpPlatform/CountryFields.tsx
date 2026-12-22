import { Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { BUSINESS_COUNTRIES, browserTimeZone } from './businessCountries';

const OTHER = '__other__';

export interface CountryChoice {
  /** A country from the list, or '' while none is picked. */
  readonly country: string;
  /** The country is not in the list: its name is typed, and the currency has to be given. */
  readonly other: boolean;
  readonly currency: string;
}

/** Whether a new workspace can be set up from this: outside the list, only the owner knows the currency. */
export const countryReady = ({ country, other, currency }: CountryChoice): boolean =>
  other
    ? country.trim() !== '' && /^[A-Za-z]{3}$/.test(currency.trim())
    : currency.trim() === '' || /^[A-Za-z]{3}$/.test(currency.trim());

/** What the server is told; it fills in the rest from the country. */
export const countryRequest = ({ country, other, currency }: CountryChoice) => ({
  country: country.trim() || undefined,
  currency: currency.trim().toUpperCase() || undefined,
  timezone: other ? browserTimeZone() || undefined : undefined,
});

/** Country and currency of a new workspace, for a two- or three-column form grid. */
export function CountryFields({
  value,
  onChange,
}: {
  readonly value: CountryChoice;
  readonly onChange: (next: CountryChoice) => void;
}) {
  const known = value.other ? undefined : BUSINESS_COUNTRIES.find((c) => c.name === value.country);
  return (
    <>
      <Field
        label="Country"
        hint={
          known
            ? `Uses ${known.currency}, ${known.taxRate > 0 ? `${known.taxRate}% sales tax` : 'no sales tax'}, and local time. You can change these later.`
            : 'Sets currency, time zone & tax.'
        }
      >
        <select
          className={INPUT_CLS}
          value={value.other ? OTHER : value.country}
          onChange={(e) =>
            onChange({
              ...value,
              country: e.target.value === OTHER ? '' : e.target.value,
              other: e.target.value === OTHER,
            })
          }
        >
          <option value="">Choose a country</option>
          {BUSINESS_COUNTRIES.map((c) => (
            <option key={c.name} value={c.name}>
              {c.name}
            </option>
          ))}
          <option value={OTHER}>Another country…</option>
        </select>
      </Field>
      {value.other && (
        <Field label="Country name" required>
          <TextInput
            autoComplete="country-name"
            value={value.country}
            onChange={(e) => onChange({ ...value, country: e.target.value })}
            required
          />
        </Field>
      )}
      <Field
        label="Currency"
        required={value.other}
        hint={
          value.other ? 'Three letters, for example GHS.' : 'Leave blank to use the country’s own.'
        }
      >
        <TextInput
          value={value.currency}
          maxLength={3}
          onChange={(e) => onChange({ ...value, currency: e.target.value.toUpperCase() })}
          placeholder={known?.currency ?? 'USD'}
          required={value.other}
        />
      </Field>
    </>
  );
}
