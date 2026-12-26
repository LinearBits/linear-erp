import { useState } from 'react';
import { CheckIcon, KeyRoundIcon, ShieldAlertIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { SettingSwitch } from '../components/AdminControls';
import { errorText } from '../lib/format';
import {
  getSignInRules,
  methodLabel,
  ownSignInTooOld,
  saveSignInRules,
  sessionChoices,
  sessionLabel,
  type SignInRules,
} from '../lib/signInRules';
import { SettingsSection, SettingsSkeleton } from '../components/SettingsSection';

const KEY = 'access:security:sign-in';

function Warning({ children }: { readonly children: string }) {
  return (
    <p className={cn(chromeText.xs, 'flex items-start gap-1.5 text-warn')} role="status">
      <ShieldAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
      {children}
    </p>
  );
}

function RulesForm({ saved, canEdit }: { readonly saved: SignInRules; readonly canEdit: boolean }) {
  const toast = useToast();
  const accepted = (rules: SignInRules) =>
    rules.methods.length === 0
      ? rules.offered
      : rules.offered.filter((m) => rules.methods.includes(m));
  const [chosen, setChosen] = useState(() => accepted(saved));
  const [limit, setLimit] = useState(saved.maxHours);
  const [saving, setSaving] = useState(false);
  const dirty = chosen.join() !== accepted(saved).join() || limit !== saved.maxHours;
  useUnsavedChanges(dirty);
  const every = chosen.length === saved.offered.length;
  const own = saved.yourMethod;
  const problem =
    chosen.length === 0
      ? 'Choose at least one way to sign in.'
      : every
        ? ''
        : !own
          ? 'Sign in to LinearBits again before you choose, so that the workspace knows how you sign in.'
          : !chosen.includes(own)
            ? `You signed in with ${methodLabel(own)}. Keep it on the list, or sign in one of the ways you chose first, so that you are not locked out.`
            : '';

  const save = async () => {
    setSaving(true);
    try {
      await saveSignInRules(every ? [] : chosen, limit);
      invalidateErpResources(KEY);
      toast.push('Sign-in rules saved', 'success');
    } catch (err) {
      toast.push(errorText(err, 'The rules did not save.'), 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <ErpStack tight>
      {saved.paused && (
        <Warning>
          LinearBits no longer offers any of the ways this workspace accepts, so every way is let in
          for now. Choose again.
        </Warning>
      )}
      <fieldset className="m-0 min-w-0 border-0 p-0" disabled={!canEdit || saving}>
        <legend className={cn(chromeText.sm, 'mb-1.5 font-medium text-ink')}>
          Ways to sign in that open the workspace
        </legend>
        <ErpGrid min="12rem" fit>
          {saved.offered.map((method) => (
            <label key={method} className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}>
              <input
                type="checkbox"
                className="size-4 accent-[var(--eh)]"
                checked={chosen.includes(method)}
                onChange={(event) =>
                  setChosen(
                    saved.offered.filter((m) =>
                      m === method ? event.target.checked : chosen.includes(m),
                    ),
                  )
                }
              />
              <span>
                {methodLabel(method)}
                {method === own && <span className="text-ink3"> (how you signed in)</span>}
              </span>
            </label>
          ))}
        </ErpGrid>
      </fieldset>
      {problem && <Warning>{problem}</Warning>}
      <Field
        label="Ask people to sign in again"
        hint="Counted from when they signed in to LinearBits, on every device. Owners too."
      >
        <select
          className={cn(INPUT_CLS, 'erp-select w-full sm:max-w-xs')}
          value={String(limit)}
          disabled={!canEdit || saving}
          onChange={(event) => setLimit(Number(event.target.value))}
        >
          {sessionChoices(saved).map((choice) => (
            <option key={choice.value} value={String(choice.value)}>
              {choice.label}
            </option>
          ))}
        </select>
      </Field>
      {limit !== saved.maxHours && ownSignInTooOld(saved, limit) && (
        <Warning>
          {`Your own sign-in is older than ${sessionLabel(limit)}, so you will have to sign in again as soon as you save.`}
        </Warning>
      )}
      <ErpGrid min="16rem" fit>
        <SettingSwitch
          checked={false}
          onChange={() => undefined}
          disabled
          label="Require two-step sign-in"
          hint="Not available: a LinearBits account has no second step yet. Google and GitHub accounts can have one of their own, but LinearBits is not told whether it was used."
        />
        <SettingSwitch
          checked={false}
          onChange={() => undefined}
          disabled
          label="Require company sign-in"
          hint="Not available: LinearBits cannot sign people in through a company's own identity provider yet."
        />
      </ErpGrid>
      {canEdit && (
        <div className="flex flex-wrap items-center gap-2">
          <Btn
            variant="primary"
            disabled={!dirty || problem !== ''}
            loading={saving}
            onClick={() => void save()}
          >
            Save sign-in rules
          </Btn>
          {dirty && !saving && (
            <span className={cn(chromeText.xs, 'text-ink3')}>Unsaved changes</span>
          )}
        </div>
      )}
    </ErpStack>
  );
}

/** What the server checks, and what it does not, in the same words for everybody. */
const CHECKED: readonly string[] = [
  'Every page, change, live update and LinearBits search in this workspace is checked against these rules, on every device.',
  'The only owner a workspace has left can always open it, whichever way they sign in, so that nobody is locked out for good. The time limit still applies: signing in again is enough.',
  'The rules say how a person signed in, not whose account it is. Anyone you invited can connect a personal Google or GitHub account to LinearBits.',
  'Tills, API keys and LinearBits support do not sign in this way. A till has its pairing and PIN rules below, a key has its own page, and what support does here is in the audit log.',
];

/** Which LinearBits sign-ins open the workspace, how long they count, and what is really enforced. */
export function SignInRulesSection({ canEdit }: { readonly canEdit: boolean }) {
  const rules = useErpResource(KEY, getSignInRules);
  const on =
    rules.data &&
    ((rules.data.methods.length > 0 && !rules.data.paused) || rules.data.maxHours > 0);
  return (
    <SettingsSection
      title="Sign-in rules"
      icon={KeyRoundIcon}
      description="Which LinearBits sign-ins open this workspace, and how long they count."
      badge={
        rules.data && (
          <Chip tone={on ? 'good' : 'muted'} icon={null}>
            {on ? 'Enforced' : 'Off'}
          </Chip>
        )
      }
    >
      {rules.error && !rules.data ? (
        <LoadFailed
          bare
          title="The sign-in rules could not load"
          error={rules.error}
          onRetry={rules.reload}
        />
      ) : !rules.data ? (
        <SettingsSkeleton />
      ) : (
        <>
          <RulesForm
            key={`${rules.data.methods.join()}|${rules.data.maxHours}|${rules.data.offered.join()}`}
            saved={rules.data}
            canEdit={canEdit}
          />
          <ul className={cn(chromeText.xs, 'm-0 flex list-none flex-col gap-1.5 p-0 text-ink3')}>
            {CHECKED.map((line) => (
              <li key={line} className="flex items-start gap-1.5">
                <CheckIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
                {line}
              </li>
            ))}
          </ul>
        </>
      )}
    </SettingsSection>
  );
}
