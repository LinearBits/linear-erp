import { Suspense, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';
import {
  areBackendCodesEnabled,
  moduleBackendCodes,
  type RecordActionExtension,
  type RecordExtension,
  type RecordExtensionProps,
  type RecordViewExtension,
} from '@linearbits/sdk';
import { Btn, chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { ErpRecord } from '@erp/kit/entity';
import { lazyOnce } from './lazyOnce';
import { ErpSection } from './PageKit';
import { PanelBoundary } from './PanelBoundary';
import { ErpRegistryContext } from './registryContext';

/**
 * What other modules add to a record (`recordExtensions` in their manifests),
 * for the modules the company has on and what the viewer may see. A page names
 * the record and places the parts; it never learns which modules fill them.
 */

interface Offered<T extends RecordExtension> {
  /** `<module>-<extension>`: unique on the page, and the tab's value in the address. */
  readonly key: string;
  readonly extension: T;
}

function useOffered(entity: string): readonly Offered<RecordExtension>[] {
  const { modules, enabledModules, can } = useContext(ErpRegistryContext);
  return useMemo(
    () =>
      modules.flatMap((module) =>
        areBackendCodesEnabled(moduleBackendCodes(module), enabledModules)
          ? (module.recordExtensions ?? [])
              .filter(
                (extension) =>
                  extension.entity === entity &&
                  areBackendCodesEnabled(extension.backendModules, enabledModules) &&
                  can(extension.permission),
              )
              .map((extension) => ({ key: `${module.id}-${extension.id}`, extension }))
          : [],
      ),
    [entity, modules, enabledModules, can],
  );
}

interface RecordPlace {
  readonly entity: string;
  readonly record: ErpRecord;
  /** Also run after an extension changed something, beside rereading the record's own reads. */
  readonly onChanged?: (() => void) | undefined;
}

function useExtensionProps({ entity, record, onChanged }: RecordPlace): RecordExtensionProps {
  const changed = useCallback(() => {
    invalidateErpResources(`entity:${entity}:`);
    onChanged?.();
  }, [entity, onChanged]);
  return { entity, recordId: String(record.id ?? ''), record, onChanged: changed };
}

function View({
  extension,
  fallback,
  ...props
}: RecordExtensionProps & {
  readonly extension: RecordViewExtension;
  readonly fallback: ReactNode;
}) {
  const Body = lazyOnce(extension, extension.load);
  return (
    <Suspense fallback={fallback}>
      <Body {...props} />
    </Suspense>
  );
}

const isView = (offered: Offered<RecordExtension>): offered is Offered<RecordViewExtension> =>
  offered.extension.slot !== 'action';
const isAction = (offered: Offered<RecordExtension>): offered is Offered<RecordActionExtension> =>
  offered.extension.slot === 'action';

/**
 * The record's added panels, each a section of its own. `tabs` also lists the
 * added tabs, folded, on a page that has no tabs to put them in.
 */
export function RecordPanels({
  tabs = false,
  flush = false,
  className,
  ...place
}: RecordPlace & {
  readonly tabs?: boolean | undefined;
  /** Stacked inside an inspector or a sheet, without frames of their own. */
  readonly flush?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  const offered = useOffered(place.entity);
  const props = useExtensionProps(place);
  if (!props.recordId) return null;
  return offered
    .filter(isView)
    .filter(({ extension }) => tabs || extension.slot === 'panel')
    .map(({ key, extension }) => (
      <ErpSection
        key={key}
        id={`ext-${key}`}
        title={extension.title}
        icon={extension.icon}
        level={flush ? 3 : 2}
        flush={flush}
        padded={extension.slot === 'panel'}
        className={className}
        defaultCollapsed={extension.slot === 'tab'}
        resetKeys={[props.recordId]}
      >
        <View {...props} extension={extension} fallback={<Skeleton className="h-16 w-full" />} />
      </ErpSection>
    ));
}

/** Whether the record has added panels, for a page that opens a side panel only when it holds something. */
export function useHasRecordPanels(entity: string): boolean {
  return useOffered(entity).some(({ extension }) => extension.slot === 'panel');
}

/** The added tabs, for the page's own tab bar. Their values never match a page's own. */
export function useRecordTabs(
  entity: string,
): readonly { readonly value: string; readonly label: string }[] {
  const offered = useOffered(entity);
  return useMemo(
    () =>
      offered
        .filter(({ extension }) => extension.slot === 'tab')
        .map(({ key, extension }) => ({ value: key, label: extension.title })),
    [offered],
  );
}

/** The open tab's body when it is an added one; nothing for the page's own tabs. */
export function RecordTab({ tab, ...place }: RecordPlace & { readonly tab: string }) {
  const offered = useOffered(place.entity).find(({ key }) => key === tab);
  const props = useExtensionProps(place);
  if (!offered || offered.extension.slot !== 'tab' || !props.recordId) return null;
  const { extension } = offered;
  return (
    <ErpSection
      title={extension.title}
      icon={extension.icon}
      collapsible={false}
      landmark
      resetKeys={[tab, props.recordId]}
    >
      <View {...props} extension={extension} fallback={<Skeleton className="h-48 w-full" />} />
    </ErpSection>
  );
}

/** A button for each added action; its sheet loads when pressed. */
export function RecordActions(place: RecordPlace) {
  const offered = useOffered(place.entity).filter(isAction);
  const props = useExtensionProps(place);
  const [open, setOpen] = useState<string | null>(null);
  if (!props.recordId || offered.length === 0) return null;
  const active = offered.find(({ key }) => key === open)?.extension;
  return (
    <>
      {offered.map(({ key, extension }) => {
        const Icon = extension.icon;
        return (
          <Btn
            key={key}
            variant="quiet"
            icon={Icon && <Icon aria-hidden="true" className="size-3.5" />}
            onClick={() => setOpen(key)}
          >
            {extension.title}
          </Btn>
        );
      })}
      {active && (
        <PanelBoundary
          what={active.title}
          resetKeys={[open]}
          fallback={(retry) => (
            <span role="alert" className={cn(chromeText.xs, 'inline-flex items-center gap-1.5')}>
              <span className="text-bad">{`${active.title} did not open.`}</span>
              <Btn size="xs" variant="quiet" onClick={retry}>
                Try again
              </Btn>
            </span>
          )}
        >
          <ActionBody {...props} extension={active} onClose={() => setOpen(null)} />
        </PanelBoundary>
      )}
    </>
  );
}

function ActionBody({
  extension,
  ...props
}: RecordExtensionProps & {
  readonly extension: RecordActionExtension;
  readonly onClose: () => void;
}) {
  const Body = lazyOnce(extension, extension.load);
  return (
    <Suspense
      fallback={
        <div role="status" className="p-3 text-[12px] text-ink3">
          Loading action…
        </div>
      }
    >
      <Body {...props} />
    </Suspense>
  );
}
