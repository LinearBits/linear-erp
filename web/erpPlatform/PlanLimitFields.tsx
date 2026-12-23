import { Field, TextInput } from '@linearbits/sdk/ui';
import type { PlatformPlan } from './api/platformApi';

const LIMITS = [
  { key: 'people_limit', label: 'People' },
  { key: 'company_limit', label: 'Companies' },
  { key: 'till_limit', label: 'Tills' },
] as const;

type Limits = Pick<PlatformPlan, (typeof LIMITS)[number]['key']>;

/** How many people, companies and tills a plan covers; an empty field is no limit. */
export function PlanLimitFields({
  plan,
  onChange,
}: {
  readonly plan: Limits;
  readonly onChange: (limits: Partial<Limits>) => void;
}) {
  return (
    <div className="space-y-1">
      <div className="erp-platform-plan-fields grid grid-cols-3 gap-2">
        {LIMITS.map(({ key, label }) => (
          <Field key={key} label={`${label} covered`} dense>
            <TextInput
              type="number"
              min={1}
              step={1}
              value={plan[key] === null || plan[key] === undefined ? '' : String(plan[key])}
              onChange={(e) =>
                onChange({ [key]: e.target.value === '' ? null : Number(e.target.value) })
              }
              placeholder="No limit"
            />
          </Field>
        ))}
      </div>
      <p className="text-xs text-ink3">
        A workspace at a limit cannot add another. A lower limit never removes or blocks what it
        already has.
      </p>
    </div>
  );
}
