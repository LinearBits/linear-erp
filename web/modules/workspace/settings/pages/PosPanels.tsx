import { useState } from 'react';
import { Link } from 'react-router-dom';
import { MonitorIcon } from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatPercent } from '@erp/kit/format';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import {
  POS_FEATURES,
  readFeatureSwitches,
  readRegisters,
  readTerminalConfig,
  type PosFeature,
  type RegisterOption,
} from '../lib/posSettings';
import { errorText, isRefused } from '../lib/common';
import { FactRow, ReadOnlyNote } from '../components/SettingsParts';

/** The company's till features (`getPosFeatureSwitches` / `setPosFeatureSwitches`); each switch saves at once. */
export function FeatureSwitches({ canConfigure }: { readonly canConfigure: boolean }) {
  const toast = useToast();
  const switches = useErpResource('settings:pos-features', async (signal) =>
    readFeatureSwitches(await callErpFunction<unknown>('getPosFeatureSwitches', {}, signal)),
  );
  const [busy, setBusy] = useState<PosFeature | null>(null);
  const [error, setError] = useState<string | null>(null);

  const flip = async (key: PosFeature, on: boolean) => {
    setBusy(key);
    setError(null);
    try {
      await callErpFunction('setPosFeatureSwitches', { [key]: on });
      invalidateErpResources('settings:pos-features');
      toast.push('Till features saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not change this feature.'));
    } finally {
      setBusy(null);
    }
  };

  return (
    <ErpSection
      title="Till features"
      domId="till-features"
      className="scroll-mt-6"
      landmark
      padded
      actions={<span className={cn(chromeText.xs, 'text-ink3')}>Saved as you switch</span>}
    >
      <ErpStack tight>
        {error && <ErpFormError>{error}</ErpFormError>}
        {switches.error && !switches.data ? (
          <LoadFailed
            bare
            title="Could not load the till features"
            error={switches.error}
            onRetry={switches.reload}
          />
        ) : !switches.data ? (
          <ErpGrid min="18rem" role="status" aria-busy="true" label="Loading till features">
            {POS_FEATURES.map((f) => (
              <Skeleton key={f.key} className="h-12" />
            ))}
          </ErpGrid>
        ) : (
          <ErpGrid as="ul" min="18rem" label="Till features">
            {POS_FEATURES.map((feature) => {
              const on = switches.data?.[feature.key] === true;
              return (
                <li key={feature.key}>
                  <ErpSwitch
                    label={feature.label}
                    hint={feature.hint}
                    checked={on}
                    busy={busy === feature.key}
                    disabled={!canConfigure || (busy !== null && busy !== feature.key)}
                    onChange={(next) => void flip(feature.key, next)}
                    className={cn(
                      'settings-row h-full rounded-[var(--radius)] border px-3 py-2 transition-colors motion-reduce:transition-none',
                      on ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]' : 'border-edge bg-panel',
                    )}
                  />
                </li>
              );
            })}
          </ErpGrid>
        )}
        {!canConfigure && switches.data && (
          <ReadOnlyNote>
            Tills pick these up on their next start. An owner or admin can change them.
          </ReadOnlyNote>
        )}
      </ErpStack>
    </ErpSection>
  );
}

const capitalize = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

/**
 * What a register's till loads (`getPosTerminalConfig`): the company's tenders
 * and caps, and its own configuration. `?register=` names the register shown.
 */
export function TerminalConfigPanel({
  registers,
  searchable,
}: {
  readonly registers: readonly RegisterOption[];
  readonly searchable: boolean;
}) {
  const registersPath = erpModulePath('pos', 'registers');
  const { canOpen } = useErpConfiguration();
  const canOpenRegisters = !canOpen || canOpen(registersPath);
  const [picked, setPicked] = useQueryParam('register', '');
  const listed = registers.find((r) => r.id === picked);
  const requested = useErpResource(
    picked && !listed ? `settings:register:${picked}` : null,
    async (signal) => readRegisters([await getEntity('Register', picked, signal)])[0] ?? null,
  );
  const requestError = requested.lastError ?? requested.error;
  const requestStatus = requested.lastErrorStatus ?? requested.errorStatus;
  const register = picked ? (listed ?? (requestError ? null : requested.data)) : registers[0];
  const registerId = register?.id ?? '';
  const options = picked && register && !listed ? [...registers, register] : registers;
  const config = useErpResource(
    registerId ? `settings:terminal:${registerId}` : null,
    async (signal) =>
      readTerminalConfig(
        await callErpFunction<unknown>('getPosTerminalConfig', { register_id: registerId }, signal),
      ),
  );
  const configError = config.lastError ?? config.error;
  const configRefused = isRefused(config.lastErrorStatus ?? config.errorStatus);

  return (
    <ErpSection
      title="What a till loads"
      domId="register-settings"
      className="scroll-mt-6"
      landmark
      padded
      resetKeys={[registerId]}
      actions={
        searchable ? (
          <RefPicker
            entity="Register"
            name="register"
            label="Register"
            value={registerId}
            onChange={setPicked}
          />
        ) : (
          options.length > 0 && (
            <select
              aria-label="Register"
              className={cn(INPUT_CLS, 'erp-select w-auto max-w-[14rem] py-1')}
              value={registerId}
              onChange={(e) => setPicked(e.target.value)}
            >
              {!registerId && (
                <option value="" disabled>
                  Choose a register
                </option>
              )}
              {options.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.code ? `${r.name} (${r.code})` : r.name}
                </option>
              ))}
            </select>
          )
        )
      }
    >
      {picked && !register ? (
        requested.loading && !requestError ? (
          <Skeleton className="h-32" ariaLabel="Loading the requested register" />
        ) : requestError && requestStatus !== 404 && !isRefused(requestStatus) ? (
          <LoadFailed
            bare
            title="Could not look up this register"
            error={requestError}
            onRetry={requested.reload}
          />
        ) : (
          <EmptyState
            icon={<MonitorIcon />}
            title="Register unavailable"
            hint="Choose a register from the current company."
          />
        )
      ) : !register ? (
        <EmptyState
          icon={<MonitorIcon />}
          title="No registers yet"
          hint="Add a register to see the settings its till loads."
          action={
            canOpenRegisters ? (
              <ButtonLink to={registersPath}>Open registers</ButtonLink>
            ) : undefined
          }
        />
      ) : configError && (!config.data || configRefused) ? (
        <LoadFailed
          bare
          title="Could not load this register’s settings"
          error={configError}
          onRetry={configRefused ? undefined : config.reload}
        />
      ) : !config.data ? (
        <Skeleton className="h-32" ariaLabel="Loading this register’s settings" />
      ) : (
        <ErpGrid min="18rem" align="start">
          <section aria-label="Company rules this till applies" className="flex flex-col gap-2">
            <h3 className={cn(chromeText.xs, 'font-semibold text-ink2')}>Payment methods</h3>
            <div className="flex flex-wrap gap-1.5">
              {config.data.tenders.map((t) => (
                <Chip key={t.key} tone={t.on ? 'good' : 'muted'}>
                  {`${t.label}${t.on ? '' : ' off'}`}
                </Chip>
              ))}
            </div>
            <h3 className={cn(chromeText.xs, 'mt-1 font-semibold text-ink2')}>Discount caps</h3>
            {config.data.discountCaps.length === 0 ? (
              <p className={cn(chromeText.xs, 'text-ink3')}>Each role keeps its built-in cap.</p>
            ) : (
              <dl className="m-0 divide-y divide-edge">
                {config.data.discountCaps.map((c) => (
                  <FactRow
                    key={c.tier}
                    label={capitalize(c.tier)}
                    value={formatPercent(c.percent)}
                  />
                ))}
              </dl>
            )}
          </section>
          <section aria-label="Terminal configuration" className="flex flex-col gap-2">
            <h3 className={cn(chromeText.xs, 'font-semibold text-ink2')}>
              {config.data.configName ?? 'Terminal configuration'}
            </h3>
            {config.data.configName === null ? (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {`${register?.name ?? 'This register'} has no terminal configuration; its till uses the defaults.`}
              </p>
            ) : config.data.entries.length === 0 ? (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                The configuration sets nothing beyond the defaults.
              </p>
            ) : (
              <dl className="m-0 divide-y divide-edge">
                {config.data.entries.map((e) => (
                  <FactRow key={e.key} label={e.label} value={e.value} />
                ))}
              </dl>
            )}
            {canOpenRegisters && (
              <Link
                to={`${registersPath}?record=${encodeURIComponent(register.id)}`}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'self-start font-medium text-[var(--eh-ink)] underline',
                )}
              >
                Open this register
              </Link>
            )}
          </section>
        </ErpGrid>
      )}
    </ErpSection>
  );
}
