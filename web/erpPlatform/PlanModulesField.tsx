import type { PlatformPluginEnablementRow } from './api/platformPlugins';
import { fetchPlatformEnablementMatrix } from './api/platformApi';
import { PlatformReadNotice } from './PlatformResults';
import { usePlatformRead } from './usePlatformRead';

function moduleTitles(
  catalog: readonly PlatformPluginEnablementRow[],
  codes: readonly string[],
): readonly (readonly [code: string, title: string])[] {
  const titles = new Map<string, string>();
  for (const row of catalog) {
    if (row.can_toggle === true && !titles.has(row.module_code))
      titles.set(row.module_code, row.title || row.module_code);
  }
  for (const code of codes) if (!titles.has(code)) titles.set(code, code);
  return [...titles].sort((a, b) => a[1].localeCompare(b[1]));
}

/**
 * The modules a plan turns on. The catalog is only served for one workspace,
 * so any workspace's copy stands for it; codes already in a plan are always
 * listed, even when the catalog no longer has them.
 */
export function PlanModulesField({
  tenantId,
  knownCodes,
  value,
  onChange,
}: {
  readonly tenantId: string | undefined;
  readonly knownCodes: readonly string[];
  readonly value: readonly string[];
  readonly onChange: (next: readonly string[]) => void;
}) {
  const catalog = usePlatformRead(tenantId ? `platform:enablement:${tenantId}` : null, (signal) =>
    fetchPlatformEnablementMatrix(signal, tenantId),
  );
  const modules = moduleTitles(catalog.data ?? [], knownCodes);
  return (
    <fieldset className="m-0 mb-3 min-w-0 border-0 p-0">
      <legend className="mb-1 p-0 text-[12px] font-medium text-ink2">
        Included modules ({value.length})
      </legend>
      <div className="max-h-60 overflow-y-auto rounded-[var(--radius)] border border-edge p-1.5">
        <PlatformReadNotice read={catalog} label="modules" />
        {modules.length ? (
          <div className="grid gap-x-3 sm:grid-cols-2">
            {modules.map(([code, title]) => (
              <label
                key={code}
                className="flex min-h-8 min-w-0 cursor-pointer items-center gap-2 px-1 text-sm text-ink pointer-coarse:min-h-11"
              >
                <input
                  type="checkbox"
                  checked={value.includes(code)}
                  onChange={(e) =>
                    onChange(
                      e.target.checked ? [...value, code] : value.filter((item) => item !== code),
                    )
                  }
                />
                <span className="min-w-0 [overflow-wrap:anywhere]">{title}</span>
              </label>
            ))}
          </div>
        ) : catalog.data || !tenantId ? (
          <p className="p-2 text-sm text-ink3">No modules to choose from yet.</p>
        ) : null}
      </div>
    </fieldset>
  );
}
