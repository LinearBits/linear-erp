import { useId, type RefObject } from 'react';
import {
  Field,
  QuickFillChips,
  SheetSection,
  TextInput,
  type DialogStepTabItem,
  type QuickFillOption,
} from '@linearbits/sdk/ui';
import { BUSINESS_COUNTRIES, type BusinessCountry } from '@erp-platform/businessCountries';

export type WorkspaceTabId = 'identity' | 'region' | 'team';

export function buildWorkspaceStepTabs(state: {
  readonly subdomainError: string | undefined;
  readonly identityReady: boolean;
  readonly identityMissingCount: number;
  readonly address: string;
  readonly currencyInvalid: boolean;
  readonly regionReady: boolean;
  readonly resolvedCurrency: string;
  readonly resolvedTimezone: string;
  readonly selectedModulesCount: number;
  readonly invitesCount: number;
}): readonly DialogStepTabItem<WorkspaceTabId>[] {
  return [
    {
      id: 'identity',
      label: 'Identity',
      description: state.subdomainError
        ? '1 error'
        : state.identityReady
          ? state.address
          : `${state.identityMissingCount} required`,
      status: state.subdomainError ? 'error' : state.identityReady ? 'complete' : 'pending',
    },
    {
      id: 'region',
      label: 'Region & Tax',
      description: state.currencyInvalid
        ? '1 error'
        : state.regionReady
          ? `${state.resolvedCurrency} · ${state.resolvedTimezone.split('/').pop() ?? state.resolvedTimezone}`
          : 'Country required',
      status: state.currencyInvalid ? 'error' : state.regionReady ? 'complete' : 'pending',
    },
    {
      id: 'team',
      label: 'Modules & Team',
      description:
        state.selectedModulesCount > 0 || state.invitesCount > 0
          ? `${state.selectedModulesCount} modules${state.invitesCount > 0 ? ` · ${state.invitesCount} invites` : ''}`
          : 'Optional',
      status: state.selectedModulesCount > 0 || state.invitesCount > 0 ? 'complete' : 'optional',
    },
  ];
}

export function CreateWorkspaceRegionSection({
  countryRef,
  country,
  currency,
  timezone,
  matchedCountry,
  currencyInvalid,
  quickCountries,
  onChangeCountry,
  onChangeCurrency,
  onChangeTimezone,
}: {
  readonly countryRef: RefObject<HTMLInputElement | null>;
  readonly country: string;
  readonly currency: string;
  readonly timezone: string;
  readonly matchedCountry: BusinessCountry | undefined;
  readonly currencyInvalid: boolean;
  readonly quickCountries: readonly QuickFillOption[];
  readonly onChangeCountry: (value: string) => void;
  readonly onChangeCurrency: (value: string) => void;
  readonly onChangeTimezone: (value: string) => void;
}) {
  const countryListId = useId();
  const optionalTag = <span className="leading-[var(--lh-tight,1.25)]">Optional</span>;

  return (
    <SheetSection
      title="Country & accounting defaults"
      description="Sets your chart of accounts, local currency, time zone, and standard sales tax."
    >
      <Field
        label="Company country"
        hint={
          matchedCountry
            ? `Applies ${matchedCountry.currency}, ${matchedCountry.timeZone}${matchedCountry.taxRate > 0 ? `, and ${matchedCountry.taxRate}% default tax` : ''}.`
            : 'Defaults to USD and UTC if no country preset matches.'
        }
        quickFill={
          <QuickFillChips
            label="Popular countries"
            options={quickCountries}
            activeValue={country.trim()}
            onPick={onChangeCountry}
          />
        }
      >
        <TextInput
          ref={countryRef}
          list={countryListId}
          autoComplete="country-name"
          value={country}
          onChange={(e) => onChangeCountry(e.target.value)}
          placeholder="Egypt"
          className="border-border-control bg-field hover:border-border-control-hover"
          required
        />
      </Field>
      <datalist id={countryListId}>
        {BUSINESS_COUNTRIES.map((item) => (
          <option key={item.name} value={item.name} />
        ))}
      </datalist>

      <div className="grid grid-cols-1 gap-4 pt-1 sm:grid-cols-2">
        <Field
          label="Book currency"
          labelOptional={optionalTag}
          error={currencyInvalid ? 'Enter a 3-letter ISO code (e.g. EGP, USD).' : undefined}
          hint={
            currencyInvalid
              ? undefined
              : matchedCountry
                ? `Blank uses ${matchedCountry.currency}.`
                : 'Three-letter ISO code.'
          }
        >
          <TextInput
            value={currency}
            maxLength={3}
            pattern="[A-Za-z]{3}"
            onChange={(e) => onChangeCurrency(e.target.value.toUpperCase())}
            placeholder={matchedCountry?.currency ?? 'EGP'}
            className="border-border-control bg-field font-mono uppercase hover:border-border-control-hover"
          />
        </Field>

        <Field
          label="Company time zone"
          labelOptional={optionalTag}
          hint={
            matchedCountry
              ? `Blank uses ${matchedCountry.timeZone}.`
              : 'Blank uses country default.'
          }
        >
          <TextInput
            value={timezone}
            onChange={(e) => onChangeTimezone(e.target.value)}
            placeholder={matchedCountry?.timeZone ?? 'Africa/Cairo'}
            className="border-border-control bg-field hover:border-border-control-hover"
          />
        </Field>
      </div>
    </SheetSection>
  );
}
