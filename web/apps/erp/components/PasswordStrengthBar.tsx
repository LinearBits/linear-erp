import { CheckIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';

export type PasswordStrengthLevel = 'empty' | 'weak' | 'fair' | 'good' | 'strong';

export interface PasswordStrengthResult {
  readonly level: PasswordStrengthLevel;
  readonly score: number;
  readonly label: string;
  readonly checks: {
    readonly length: boolean;
    readonly mixedCase: boolean;
    readonly digit: boolean;
    readonly symbol: boolean;
  };
}

const LEVEL_META: Readonly<
  Record<
    Exclude<PasswordStrengthLevel, 'empty'>,
    { readonly label: string; readonly barClass: string; readonly textClass: string }
  >
> = {
  weak: { label: 'Weak', barClass: 'bg-bad', textClass: 'text-bad' },
  fair: { label: 'Fair', barClass: 'bg-warn', textClass: 'text-warn' },
  good: { label: 'Good', barClass: 'bg-[var(--eh)]', textClass: 'text-[var(--eh-ink)]' },
  strong: { label: 'Strong', barClass: 'bg-good', textClass: 'text-good' },
};

/** Zero-dependency heuristic password strength scorer matching the ERP password policy. */
export function scorePasswordStrength(password: string, minLength = 12): PasswordStrengthResult {
  const checks = {
    length: password.length >= minLength,
    mixedCase: /[a-z]/.test(password) && /[A-Z]/.test(password),
    digit: /\d/.test(password),
    symbol: /[^a-zA-Z0-9]/.test(password),
  };
  if (!password) {
    return { level: 'empty', score: 0, label: '', checks };
  }
  let score = 0;
  if (password.length >= 8) score += 1;
  if (checks.length) score += 1;
  if (checks.mixedCase) score += 1;
  if (checks.digit) score += 1;
  if (checks.symbol) score += 1;

  const level: PasswordStrengthLevel =
    score <= 1 ? 'weak' : score === 2 ? 'fair' : score <= 4 ? 'good' : 'strong';

  return { level, score, label: LEVEL_META[level].label, checks };
}

/**
 * Visual password strength meter with live requirement pills
 * (ported from archived linear-erp Supabase `PasswordStrengthBar`).
 */
export function PasswordStrengthBar({
  password,
  minLength = 12,
  showChecklist = true,
  className,
}: {
  readonly password: string;
  readonly minLength?: number | undefined;
  readonly showChecklist?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  const result = scorePasswordStrength(password, minLength);
  if (result.level === 'empty') return null;

  const meta = LEVEL_META[result.level];
  const fillPct = Math.min(100, (result.score / 5) * 100);
  const rules = [
    { key: 'len', label: `${minLength}+ chars`, met: result.checks.length },
    { key: 'case', label: 'A–Z & a–z', met: result.checks.mixedCase },
    { key: 'digit', label: 'Digit', met: result.checks.digit },
    { key: 'sym', label: 'Symbol', met: result.checks.symbol },
  ] as const;

  return (
    <div className={cn('mt-1.5 flex flex-col gap-1.5', className)}>
      <div className="flex items-center gap-2">
        <div
          className="h-1.5 flex-1 overflow-hidden rounded-full bg-panel2"
          role="meter"
          aria-valuenow={result.score}
          aria-valuemin={0}
          aria-valuemax={5}
          aria-label={`Password strength: ${meta.label}`}
        >
          <div
            className={cn('h-full rounded-full transition-[width] duration-200', meta.barClass)}
            style={{ width: `${fillPct}%` }}
          />
        </div>
        <span className={cn(chromeText.xs, 'shrink-0 font-semibold', meta.textClass)}>
          {meta.label}
        </span>
      </div>
      {showChecklist && (
        <ul className="m-0 flex list-none flex-wrap gap-1 p-0" aria-label="Password requirements">
          {rules.map((rule) => (
            <li
              key={rule.key}
              className={cn(
                'inline-flex items-center gap-1 rounded-full border px-1.5 py-0.5 text-[12px]',
                rule.met
                  ? 'border-good/35 bg-goodbg text-good'
                  : 'border-edge bg-panel2/60 text-ink3',
              )}
            >
              {rule.met && <CheckIcon aria-hidden="true" className="size-2.5" strokeWidth={3} />}
              <span>{rule.label}</span>
              <span className="sr-only">{rule.met ? '(met)' : '(not met)'}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
