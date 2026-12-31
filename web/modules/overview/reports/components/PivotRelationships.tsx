import { useContext, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, ExternalLinkIcon, GitForkIcon } from 'lucide-react';
import { areBackendCodesEnabled, moduleBackendCodes } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { ErpRegistryContext, type ErpRegistryValue } from '@erp/components/registryContext';
import { erpModulePath } from '@erp/erpPaths';
import { matchTerms } from '@erp/kit/termSearch';
import type { PivotEntity } from '../lib/pivotCatalog';

function reportSources(
  available: readonly PivotEntity[],
  { modules, enabledModules, can }: ErpRegistryValue,
) {
  const sources = available.flatMap((report) => {
    const mount = report.surface;
    const module = modules.find((item) => item.id === mount?.module);
    const surface = module?.entities?.find(
      (item) => item.id === mount?.id && item.entity === report.entity,
    );
    if (
      !module ||
      !surface ||
      !can(`${surface.resource}:view`) ||
      !areBackendCodesEnabled(moduleBackendCodes(module), enabledModules) ||
      !areBackendCodesEnabled(surface.backendModules, enabledModules)
    )
      return [];
    return [{ report, surface, path: erpModulePath(module.id, surface.id) }];
  });
  return sources.map((source) => ({
    ...source,
    references: source.surface.fields.flatMap((field) => {
      if (field.type !== 'ref') return [];
      const target = sources.find((candidate) => candidate.report.entity === field.refEntity);
      return target ? [{ field: field.label, target: target.report }] : [];
    }),
  }));
}

export function PivotRelationships({
  available,
  reportEntity,
}: {
  readonly available: readonly PivotEntity[];
  readonly reportEntity: PivotEntity;
}) {
  const registry = useContext(ErpRegistryContext);
  const sources = useMemo(() => reportSources(available, registry), [available, registry]);
  const connected = sources.filter(
    (source) =>
      source.references.length ||
      sources.some((item) => item.references.some((ref) => ref.target.id === source.report.id)),
  );
  const [selectedId, setSelectedId] = useState('');
  const [search, setSearch] = useState('');
  const heading = useRef<HTMLHeadingElement>(null);
  const selected =
    connected.find((item) => item.report.id === selectedId) ??
    connected.find((item) => item.report.id === reportEntity.id) ??
    connected.find((item) => item.report.id === 'sales-orders') ??
    connected[0];
  if (!selected) return null;
  const inspect = (id: string) => {
    setSelectedId(id);
    setSearch('');
    heading.current?.focus();
  };
  const matches = matchTerms(search);
  const choices = connected.filter((source) => matches(source.report.label, source.report.group));
  const usedBy = connected.flatMap((source) =>
    source.references
      .filter((ref) => ref.target.id === selected.report.id)
      .map((ref) => ({ field: ref.field, target: source.report })),
  );
  const neighbours = (label: string, connections: typeof usedBy) => (
    <section aria-label={label} className="min-w-0 space-y-1.5">
      <h4 className={cn(chromeText.xs, 'font-semibold text-ink3')}>{label}</h4>
      {connections.length ? (
        connections.map(({ field, target }) => (
          <button
            tabIndex={0}
            key={target.id + field}
            type="button"
            onClick={() => inspect(target.id)}
            className={cn(
              focusRing,
              'group flex w-full items-center gap-2 rounded-md border border-edge bg-panel px-3 py-2 text-start hover:bg-panel2',
            )}
          >
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
                {target.label}
              </span>
              <span className={cn(chromeText.xs, 'block text-ink3')}>{field}</span>
            </span>
            <ArrowRightIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
          </button>
        ))
      ) : (
        <p className={cn(chromeText.xs, 'text-ink3')}>No linked report sources.</p>
      )}
    </section>
  );
  return (
    <details className="min-w-0 rounded-[var(--radius)] border border-edge bg-panel print:hidden">
      <summary
        className={cn(
          focusRing,
          chromeText.sm,
          'cursor-pointer rounded-[var(--radius)] px-3 py-3 font-semibold text-ink',
        )}
      >
        <span className="inline-flex items-center gap-2 align-middle">
          <GitForkIcon aria-hidden="true" className="size-4 text-ink3" />
          Record relationships
        </span>
      </summary>
      <div className="grid min-w-0 gap-3 border-t border-edge p-3">
        <SearchField
          value={search}
          onChange={setSearch}
          label="Find a related record type"
          placeholder="Find a record type…"
        />
        {search.trim() && (
          <div aria-label="Matching record types" className="flex flex-wrap gap-1.5">
            {choices.length ? (
              choices.map(({ report }) => (
                <button
                  key={report.id}
                  tabIndex={0}
                  type="button"
                  onClick={() => inspect(report.id)}
                  className={cn(
                    focusRing,
                    chromeText.sm,
                    'rounded-md border border-edge px-2.5 py-1.5 text-ink hover:bg-panel2',
                  )}
                >
                  {report.label}
                </button>
              ))
            ) : (
              <p role="status" className={cn(chromeText.sm, 'text-ink3')}>
                No matching record types.
              </p>
            )}
          </div>
        )}
        <div className="grid min-w-0 items-start gap-3 rounded-md bg-panel2 p-3 md:grid-cols-3">
          {neighbours('References', selected.references)}
          <div className="order-first min-w-0 rounded-md border border-edge bg-panel px-3 py-2 md:order-none">
            <h3
              tabIndex={-1}
              ref={heading}
              className={cn(focusRing, chromeText.base, 'rounded font-semibold text-ink')}
            >
              {selected.report.label}
            </h3>
            <Link
              to={selected.path}
              className={cn(
                focusRing,
                chromeText.xs,
                'mt-1 inline-flex items-center gap-1 rounded text-accent-text underline',
              )}
            >
              Open records
              <ExternalLinkIcon aria-hidden="true" className="size-3" />
            </Link>
          </div>
          {neighbours('Referenced by', usedBy)}
        </div>
      </div>
    </details>
  );
}
