import { chromeText, cn } from '@linearbits/sdk/ui';
import { resourceLabel } from '../lib/permissionAreas';
import { OWN_RECORD_AREAS, type RecordScope, type RoleSettings } from '../lib/roleRules';

const SCOPES: readonly {
  readonly value: RecordScope;
  readonly label: string;
  readonly hint: string;
}[] = [
  {
    value: 'company',
    label: 'Everything in the company',
    hint: 'Every branch and everybody’s work.',
  },
  {
    value: 'locations',
    label: 'Only chosen branches',
    hint: 'You choose the branches on each person who holds the role. Stock, tills, till sales, returns, invoices and goods received are kept by branch. Customers, products, orders and payments are not, so they still show in full.',
  },
  {
    value: 'own',
    label: 'Only their own records',
    hint: 'Their employee record, and the sales orders and invoices they made or look after.',
  },
];

/** Whose records a role reaches. */
export function RoleRecordsTab({
  settings,
  disabled,
  onChange,
}: {
  readonly settings: RoleSettings;
  readonly disabled: boolean;
  readonly onChange: (next: RoleSettings) => void;
}) {
  const toggle = (area: string) =>
    onChange({
      ...settings,
      ownRecords: settings.ownRecords.includes(area)
        ? settings.ownRecords.filter((r) => r !== area)
        : [...settings.ownRecords, area],
    });
  return (
    <div className="flex flex-col gap-3">
      <fieldset disabled={disabled} className="flex flex-col gap-1.5">
        <legend className={cn(chromeText.xs, 'mb-1 font-medium text-ink2')}>
          This role works with
        </legend>
        {SCOPES.map((scope) => (
          <label
            key={scope.value}
            className="flex min-h-11 cursor-pointer items-start gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2"
          >
            <input
              type="radio"
              name="role-records"
              className="mt-0.5"
              checked={settings.scope === scope.value}
              onChange={() => onChange({ ...settings, scope: scope.value })}
            />
            <span className="min-w-0">
              <span className={cn(chromeText.sm, 'block font-medium text-ink')}>{scope.label}</span>
              <span className={cn(chromeText.xs, 'block text-ink3')}>{scope.hint}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {settings.scope === 'own' && (
        <fieldset disabled={disabled} className="flex flex-col gap-1.5">
          <legend className={cn(chromeText.xs, 'mb-1 font-medium text-ink2')}>
            Also only the ones they added
          </legend>
          <div className="grid gap-1.5 sm:grid-cols-2">
            {OWN_RECORD_AREAS.map((area) => (
              <label
                key={area}
                className={cn(
                  chromeText.sm,
                  'flex min-h-11 items-center gap-2 text-ink sm:min-h-8',
                )}
              >
                <input
                  type="checkbox"
                  checked={settings.ownRecords.includes(area)}
                  onChange={() => toggle(area)}
                />
                {resourceLabel(area)}
              </label>
            ))}
          </div>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Whatever is not ticked shows for the whole company, if the permissions allow it.
          </p>
        </fieldset>
      )}
    </div>
  );
}
