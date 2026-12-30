import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import {
  missingNumbers,
  type PayrollRegister,
  type RegisterEmployee,
} from '../lib/payrollRegister';

const NAMED = 5;

function Who({
  people,
  what,
}: {
  readonly people: readonly RegisterEmployee[];
  readonly what: string;
}) {
  const canOpenEmployee = useErpCan()('employees:view');
  if (people.length === 0) return null;
  return (
    <p>
      {`${countOf(people.length, 'employee')} paid without ${what}: `}
      {people.slice(0, NAMED).map((person, i) => (
        <span key={person.id}>
          {i > 0 && ', '}
          {canOpenEmployee ? (
            <Link
              to={`${erpModulePath('hr', 'profile')}?id=${encodeURIComponent(person.id)}`}
              className={cn(focusRing, 'rounded font-medium text-ink underline')}
            >
              {person.name}
            </Link>
          ) : (
            person.name
          )}
        </span>
      ))}
      {people.length > NAMED ? ` and ${people.length - NAMED} more.` : '.'}
    </p>
  );
}

/** Names who was paid without a tax or insurance number the returns ask for. */
export function MissingNumbers({ register }: { readonly register: PayrollRegister }) {
  const { taxId, insurance } = missingNumbers(register);
  if (taxId.length === 0 && insurance.length === 0) return null;
  return (
    <div
      role="note"
      className={cn(
        chromeText.sm,
        'flex flex-col gap-1 rounded-[var(--radius)] border border-warn bg-warnbg px-3 py-2 text-ink2',
      )}
    >
      <Who people={taxId} what="a tax number while tax was withheld" />
      <Who people={insurance} what="an insurance number while a scheme was paid into" />
    </div>
  );
}
