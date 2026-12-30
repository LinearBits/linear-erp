import { useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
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
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { CopyButton } from '@erp/components/CopyButton';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import {
  POS_FEATURES,
  compareTerminalSettings,
  readFeatureSwitches,
  readRegisters,
  readTerminalConfig,
  type PosFeature,
  type RegisterOption,
  type TerminalConfigView,
} from '../lib/posSettings';
import { errorText, isRefused } from '../lib/common';
import { SettingRows, SETTINGS_COLUMN } from '../components/SettingRows';
import { FactRow } from '../components/SettingsParts';

/** The company's till features (`getPosFeatureSwitches` / `setPosFeatureSwitches`); each switch saves at once. */
export function FeatureSwitches({ canConfigure }: { readonly canConfigure: boolean }) {
  const toast = useToast();
  const switches = useReviewResource('settings:pos-features', async (signal) =>
    readFeatureSwitches(await callErpFunction<unknown>('getPosFeatureSwitches', {}, signal)),
  );
  const [busy, setBusy] = useState<PosFeature | null>(null);
  const [error, setError] = useState<string | null>(null);
  const stale = switches.lastError ?? switches.error;
  const disabled = !canConfigure || busy !== null || switches.loading || Boolean(stale);

  const flip = async (key: PosFeature, on: boolean) => {
    if (disabled) return;
    setBusy(key);
    setError(null);
    try {
      await callErpFunction('setPosFeatureSwitches', { [key]: on });
      invalidateErpResources('settings:pos-features');
      invalidateErpResources('settings:terminal:');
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
      className={cn(SETTINGS_COLUMN, 'scroll-mt-6')}
      landmark
      padded={!switches.data}
      actions={<span className={cn(chromeText.xs, 'text-ink3')}>Saved as you switch</span>}
    >
      {stale ? (
        <LoadFailed
          bare
          title="Could not load the till features"
          error={stale}
          onRetry={switches.reload}
        />
      ) : !switches.data ? (
        <ErpStack tight role="status" aria-busy="true" aria-label="Loading till features">
          {POS_FEATURES.map((f) => (
            <Skeleton key={f.key} className="h-12" />
          ))}
        </ErpStack>
      ) : (
        <>
          {error && <ErpFormError className="m-3">{error}</ErpFormError>}
          <SettingRows>
            {POS_FEATURES.map((feature) => (
              <ErpSwitch
                key={feature.key}
                className="settings-row"
                label={feature.label}
                hint={feature.hint}
                checked={switches.data?.[feature.key] === true}
                busy={busy === feature.key}
                disabled={disabled}
                onChange={(next) => void flip(feature.key, next)}
              />
            ))}
            {!canConfigure && (
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                Tills pick these up on their next start. An owner or admin can change them.
              </p>
            )}
          </SettingRows>
        </>
      )}
    </ErpSection>
  );
}

const capitalize = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

function useTerminalConfig(registerId: string) {
  return useReviewResource(registerId ? `settings:terminal:${registerId}` : null, async (signal) =>
    readTerminalConfig(
      await callErpFunction<unknown>('getPosTerminalConfig', { register_id: registerId }, signal),
    ),
  );
}

function RegisterComparison({
  register,
  current,
  options,
  searchable,
}: {
  readonly register: RegisterOption;
  readonly current: TerminalConfigView;
  readonly options: readonly RegisterOption[];
  readonly searchable: boolean;
}) {
  const [otherId, setOtherId] = useState('');
  const other = useTerminalConfig(otherId === register.id ? '' : otherId);
  const error = other.lastError ?? other.error;
  const differences = other.data ? compareTerminalSettings(current, other.data) : [];
  if (!searchable && options.length < 2) return null;
  return (
    <ErpStack tight>
      <div className="flex flex-wrap items-center gap-2">
        <span className={cn(chromeText.sm, 'text-ink2')}>Compare with</span>
        {searchable ? (
          <RefPicker
            entity="Register"
            name="compare"
            label="Compare register"
            value={otherId}
            onChange={setOtherId}
          />
        ) : (
          <select
            aria-label="Compare register"
            className={cn(INPUT_CLS, 'erp-select w-auto max-w-[14rem]')}
            value={otherId}
            onChange={(e) => setOtherId(e.target.value)}
          >
            <option value="">Choose a register</option>
            {options
              .filter((r) => r.id !== register.id)
              .map((r) => (
                <option key={r.id} value={r.id}>
                  {r.code ? `${r.name} (${r.code})` : r.name}
                </option>
              ))}
          </select>
        )}
      </div>
      {otherId && otherId === register.id ? (
        <p className="text-ink3">Choose a different register.</p>
      ) : error ? (
        <LoadFailed bare title="Could not compare registers" error={error} onRetry={other.reload} />
      ) : otherId && (other.loading || !other.data) ? (
        <Skeleton className="h-16" ariaLabel="Loading comparison" />
      ) : otherId && differences.length === 0 ? (
        <p className={cn(chromeText.sm, 'text-ink3')}>The displayed settings match.</p>
      ) : otherId ? (
        <div className="overflow-x-auto">
          <table
            aria-label="Register differences"
            className={cn(chromeText.sm, 'w-full text-start')}
          >
            <thead>
              <tr>
                <th className="text-start">Setting</th>
                <th className="text-start">{register.name}</th>
                <th className="text-start">
                  {options.find((r) => r.id === otherId)?.name ?? 'Other register'}
                </th>
              </tr>
            </thead>
            <tbody>
              {differences.map((item) => (
                <tr key={item.key} className="border-t border-edge">
                  <th scope="row" className="py-2 text-start font-medium">
                    {item.label}
                  </th>
                  <td>{item.current}</td>
                  <td>{item.other}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </ErpStack>
  );
}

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
  const { pathname } = useLocation();
  const [enabledOnly, setEnabledOnly] = useState(false);
  const { canOpen } = useErpConfiguration();
  const canOpenRegisters = !canOpen || canOpen(registersPath);
  const [picked, setPicked] = useQueryParam('register', '');
  const listed = registers.find((r) => r.id === picked);
  const requested = useReviewResource(
    picked && !listed ? `settings:register:${picked}` : null,
    async (signal) => readRegisters([await getEntity('Register', picked, signal)])[0] ?? null,
  );
  const requestError = requested.lastError ?? requested.error;
  const requestStatus = requested.lastErrorStatus ?? requested.errorStatus;
  const register = picked ? (listed ?? (requestError ? null : requested.data)) : registers[0];
  const registerId = register?.id ?? '';
  const options = picked && register && !listed ? [...registers, register] : registers;
  const config = useTerminalConfig(registerId);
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
        <div className="flex flex-wrap items-center gap-2">
          {searchable ? (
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
          )}
          {register && (
            <CopyButton
              text="Copy register link"
              value={
                new URL(
                  `${pathname}?register=${encodeURIComponent(register.id)}#register-settings`,
                  window.location.origin,
                ).href
              }
            />
          )}
        </div>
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
      ) : configError ? (
        <LoadFailed
          bare
          title="Could not load this register’s settings"
          error={configError}
          onRetry={configRefused ? undefined : config.reload}
        />
      ) : !config.data || config.loading ? (
        <Skeleton className="h-32" ariaLabel="Loading this register’s settings" />
      ) : (
        <ErpStack>
          <ErpGrid min="18rem" align="start">
            <section aria-label="Company rules this till applies" className="flex flex-col gap-2">
              <h3 className={cn(chromeText.xs, 'font-semibold text-ink2')}>Payment methods</h3>
              <ErpSwitch
                label="Enabled methods only"
                checked={enabledOnly}
                onChange={setEnabledOnly}
              />
              <div className="flex flex-wrap gap-1.5">
                {config.data.tenders
                  .filter((t) => !enabledOnly || t.on)
                  .map((t) => (
                    <Chip key={t.key} tone={t.on ? 'good' : 'muted'}>
                      {`${t.label}${t.on ? '' : ' off'}`}
                    </Chip>
                  ))}
              </div>
              {!config.data.tenders.some((t) => t.on) && (
                <p className={cn(chromeText.sm, 'text-warn')}>No payment methods enabled</p>
              )}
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
          <RegisterComparison
            key={registerId}
            register={register}
            current={config.data}
            options={options}
            searchable={searchable}
          />
        </ErpStack>
      )}
    </ErpSection>
  );
}
