import { useDeferredValue, useMemo } from 'react';
import { Link } from 'react-router-dom';
import { BoxesIcon, Code2Icon, FunctionSquareIcon, KeyRoundIcon, RouteIcon } from 'lucide-react';
import { apiUrl } from '@linearbits/shared/api/request';
import { Chip, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, showingOf } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  API_ENTITIES,
  API_FUNCTIONS,
  API_READ_ONLY_ENTITIES,
  API_READ_ONLY_FUNCTIONS,
  API_ROUTES,
} from '../lib/apiCatalog';
import {
  apiAreas,
  entityEndpoints,
  functionEndpoint,
  listExample,
  type ApiRoute,
} from '../lib/apiDocs';

type Tab = 'records' | 'functions' | 'all';

const TABS = [
  { value: 'records', label: 'Records' },
  { value: 'functions', label: 'Functions' },
  { value: 'all', label: 'All endpoints' },
] as const;
const TAB_VALUES: readonly Tab[] = TABS.map((t) => t.value);

const METHOD_TONE: Readonly<Record<string, 'good' | 'accent' | 'warn' | 'bad' | 'default'>> = {
  GET: 'good',
  POST: 'accent',
  PUT: 'warn',
  PATCH: 'warn',
  DELETE: 'bad',
};

const READ_ONLY_ENTITIES = new Set(API_READ_ONLY_ENTITIES);
const READ_ONLY_FUNCTIONS = new Set(API_READ_ONLY_FUNCTIONS);
const METHODS = [...new Set(API_ROUTES.map(([method]) => method))].sort();
const FUNCTION_LIMIT = 120;

const REQUEST_HEADERS = [
  'Authorization: Bearer lb_…        # or  X-API-Key: lb_…',
  'X-API-Version: v1',
  'Content-Type: application/json',
  'Idempotency-Key: <uuid>            # writes: a retry with the same key is not applied twice',
].join('\n');

function RouteList({
  routes,
  label,
}: {
  readonly routes: readonly ApiRoute[];
  readonly label: string;
}) {
  return (
    <ul aria-label={label} className="divide-y divide-edge">
      {routes.map(([method, path]) => (
        <li
          key={`${method} ${path}`}
          className="flex min-w-0 items-center gap-2 px-[var(--erp-cell-x,0.75rem)] py-1.5"
        >
          <span className="w-16 shrink-0">
            <Chip tone={METHOD_TONE[method] ?? 'default'} icon={null} mono>
              {method}
            </Chip>
          </span>
          <code className={cn(chromeText.xs, 'min-w-0 flex-1 break-all font-mono text-ink')}>
            {path}
          </code>
          <CopyButton value={path} label={`Copy ${method} ${path}`} />
        </li>
      ))}
    </ul>
  );
}

function Code({ children }: { readonly children: string }) {
  return <code className="font-mono text-ink">{children}</code>;
}

/**
 * `/erp/knowledge/api`: the API reference for developers (linear-erp
 * `APIDocumentation`), read from the routes and OpenAPI metadata the backend
 * publishes (mirrored in `apiCatalog.ts`): how to authenticate, the record
 * routes for any entity, the business functions, and every endpoint by area.
 * The tab (`?tab=`), entity (`?entity=`) and search (`?q=`) live in the URL.
 */
export default function ApiReferencePage() {
  const can = useErpCan();
  const [tab, setTab] = useQueryParam<Tab>('tab', 'records', { allowed: TAB_VALUES });
  const [entity, setEntity] = useQueryParam<string>('entity', 'customer', {
    allowed: API_ENTITIES,
  });
  const [typed, setFilter] = useQueryText('q');
  const [method, setMethod] = useQueryParam('method', '', { allowed: METHODS });
  const [access, setAccess] = useQueryParam('access', '', { allowed: ['read'] });
  const filter = useDeferredValue(typed);
  const [showAll, setShowAll] = useScreenPref<boolean>('allFunctions', false);
  const base = useMemo(() => {
    const url = apiUrl('/api/v1');
    return url.startsWith('/') && typeof window !== 'undefined'
      ? `${window.location.origin}${url}`
      : url;
  }, []);
  const needle = filter.trim().toLowerCase();
  const routes = useMemo(
    () => (method ? API_ROUTES.filter(([verb]) => verb === method) : API_ROUTES),
    [method],
  );
  const areas = useMemo(() => apiAreas(routes, filter), [routes, filter]);
  const records = useMemo(
    () => entityEndpoints(routes, entity, READ_ONLY_ENTITIES.has(entity)),
    [routes, entity],
  );
  const example = listExample(base, entity);
  const functionNeedle = needle.replace(/^(?:post\s+)?(?:\/api\/v1)?\/functions\//, '');
  const functions = useMemo(
    () =>
      API_FUNCTIONS.filter(
        (fn) =>
          (access !== 'read' || READ_ONLY_FUNCTIONS.has(fn)) &&
          (!functionNeedle || fn.toLowerCase().includes(functionNeedle)),
      ),
    [functionNeedle, access],
  );
  const limited = !showAll && functions.length > FUNCTION_LIMIT;
  const shownFunctions = limited ? functions.slice(0, FUNCTION_LIMIT) : functions;
  const noMatches = (what: 'function' | 'endpoint') => (
    <NoMatches
      icon={what === 'function' ? <FunctionSquareIcon /> : <RouteIcon />}
      title={needle ? `No ${what} matches “${filter.trim()}”` : `No ${what} matches these filters`}
      hint={
        what === 'function'
          ? 'Try part of the name, like invoice or stock.'
          : 'Try a path segment, like bulk or invoices.'
      }
      onClear={() => {
        setFilter('');
        setMethod(null);
        setAccess(null);
      }}
      clearLabel={method || access ? 'Clear filters' : 'Clear the search'}
    />
  );

  return (
    <ErpPage
      size="default"
      icon={Code2Icon}
      eyebrow="Knowledge"
      title="API reference"
      description="Connect your own tools to this workspace: the routes, records and business functions the LinearBits ERP API serves."
    >
      <ErpStack>
        <KpiRow label="API summary">
          <StatTile
            label="Endpoints"
            value={formatCount(API_ROUTES.length)}
            hint="Tenant routes under /api/v1"
            icon={RouteIcon}
          />
          <StatTile
            label="Entities"
            value={formatCount(API_ENTITIES.length)}
            hint={`${formatCount(API_READ_ONLY_ENTITIES.length)} read-only`}
            icon={BoxesIcon}
          />
          <StatTile
            label="Functions"
            value={formatCount(API_FUNCTIONS.length)}
            hint={`${formatCount(API_READ_ONLY_FUNCTIONS.length)} only read`}
            icon={FunctionSquareIcon}
          />
        </KpiRow>

        <ErpSection
          title="Calling the API"
          icon={KeyRoundIcon}
          padded
          bodyClassName={cn(chromeText.sm, 'flex flex-col gap-2 text-ink2')}
        >
          <p>
            Base URL <code className="font-mono break-all text-ink">{base}</code>. Requests and
            answers are JSON.
            <CopyButton value={base} label="Copy base URL" />
          </p>
          <pre
            role="region"
            tabIndex={0}
            aria-label="Request headers"
            className={cn(
              focusRing,
              chromeText.xs,
              'overflow-x-auto rounded-[calc(var(--radius)-2px)] border border-edge bg-panel2 p-2 font-mono text-ink',
            )}
          >
            {REQUEST_HEADERS}
          </pre>
          <p className="flex flex-wrap items-center gap-1.5">
            <KeyRoundIcon aria-hidden="true" className="size-3.5 text-[var(--eh,var(--accent))]" />
            An API key belongs to one company and carries the permissions you give it.
            {can('apikey:view') && (
              <Link
                to={erpModulePath('access', 'api-keys')}
                className={cn(
                  focusRing,
                  'font-medium text-[var(--eh-ink,var(--accent))] hover:underline',
                )}
              >
                Manage API keys
              </Link>
            )}
          </p>
          <p>
            Lists: <Code>{'POST …/entities/{entity}/filter'}</Code> with <Code>filters</Code>,{' '}
            <Code>page</Code>, <Code>size</Code> (up to 200), <Code>sort</Code> and{' '}
            <Code>fields</Code>. Only indexed fields filter; lifecycle steps (post, approve, cancel)
            are functions, not saves.
          </p>
        </ErpSection>

        <ErpToolbar
          label="Browse the reference"
          sticky
          start={
            <>
              <Segments
                label="Reference"
                options={TABS}
                value={tab}
                onChange={(next) => {
                  setFilter('');
                  setTab(next, { push: true, resets: ['method', 'access'] });
                }}
              />
              {tab === 'records' ? (
                <label
                  className={cn(chromeText.xs, 'flex items-center gap-2 font-medium text-ink2')}
                >
                  Entity
                  <select
                    className={cn(INPUT_CLS, 'erp-select w-60 max-w-full')}
                    value={entity}
                    onChange={(e) => setEntity(e.target.value, { push: true })}
                  >
                    {API_ENTITIES.map((name) => (
                      <option key={name} value={name}>
                        {READ_ONLY_ENTITIES.has(name) ? `${name} (read-only)` : name}
                      </option>
                    ))}
                  </select>
                </label>
              ) : (
                <SearchField
                  value={typed}
                  onChange={setFilter}
                  onClear={() => setFilter('')}
                  label={tab === 'functions' ? 'Find a function' : 'Find an endpoint'}
                  className="w-64 max-w-full"
                  slashFocus
                />
              )}
              {tab === 'functions' ? (
                <ErpSwitch
                  label="Read-only functions"
                  checked={access === 'read'}
                  onChange={(on) => setAccess(on ? 'read' : null)}
                />
              ) : (
                <select
                  className={cn(INPUT_CLS, 'erp-select w-auto max-w-full')}
                  aria-label="HTTP method"
                  value={method}
                  onChange={(e) => setMethod(e.target.value)}
                >
                  <option value="">All methods</option>
                  {METHODS.map((verb) => (
                    <option key={verb} value={verb}>
                      {verb}
                    </option>
                  ))}
                </select>
              )}
            </>
          }
        />

        {tab === 'records' && (
          <ErpSection
            id="entity-routes"
            title={`Routes for ${entity}`}
            count={records.length}
            landmark
            resetKeys={[entity, method]}
          >
            {READ_ONLY_ENTITIES.has(entity) && (
              <p className={cn(chromeText.xs, 'border-b border-edge px-3 py-2 text-warn')}>
                This entity is read-only here: its writes go through business functions.
              </p>
            )}
            {records.length ? (
              <RouteList routes={records} label={`Routes for ${entity}`} />
            ) : (
              <NoMatches
                title={`No ${method} routes for ${entity}`}
                onClear={() => setMethod(null)}
                clearLabel="Show all methods"
              />
            )}
            <div className="border-t border-edge p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className={cn(chromeText.sm, 'font-medium text-ink')}>List {entity} IDs</span>
                <CopyButton label="Copy cURL example" text="Copy cURL example" value={example} />
              </div>
              <pre
                className={cn(
                  chromeText.xs,
                  'mt-2 overflow-x-auto rounded-md bg-panel2 p-2 font-mono text-ink',
                )}
                aria-label="List request example"
                tabIndex={0}
              >
                {example}
              </pre>
            </div>
          </ErpSection>
        )}

        {tab === 'functions' &&
          (functions.length === 0 ? (
            noMatches('function')
          ) : (
            <ErpSection
              id="functions"
              title="POST /api/v1/functions/{fn}"
              count={functions.length}
              landmark
              resetKeys={[needle, showAll, access]}
              actions={
                functions.length > FUNCTION_LIMIT ? (
                  <ErpSwitch label="Show all" checked={showAll} onChange={setShowAll} />
                ) : null
              }
            >
              <ErpGrid as="ul" min="15rem" label="Business functions" className="gap-y-0 p-2">
                {shownFunctions.map((fn) => (
                  <li key={fn} className="flex min-w-0 items-center gap-1.5 px-1 py-1">
                    <code
                      className={cn(chromeText.xs, 'min-w-0 flex-1 break-all font-mono text-ink')}
                      title={functionEndpoint(fn)}
                    >
                      {fn}
                    </code>
                    {READ_ONLY_FUNCTIONS.has(fn) && (
                      <Chip tone="good" icon={null}>
                        Reads
                      </Chip>
                    )}
                    <CopyButton label={`Copy endpoint for ${fn}`} value={functionEndpoint(fn)} />
                  </li>
                ))}
              </ErpGrid>
              {limited && (
                <p className={cn(chromeText.xs, 'border-t border-edge px-3 py-2 text-ink3')}>
                  {`${showingOf(FUNCTION_LIMIT, functions.length, 'function')}. Search to narrow them.`}
                </p>
              )}
            </ErpSection>
          ))}

        {tab === 'all' &&
          (areas.length === 0 ? (
            noMatches('endpoint')
          ) : (
            <ErpStack tight>
              {areas.map((area) => (
                <ErpSection
                  key={area.id}
                  id={`area-${area.id}`}
                  title={area.title}
                  description={area.description}
                  keepDescription
                  count={area.routes.length}
                  collapsible={!needle && !method}
                  defaultCollapsed={area.id !== 'entities'}
                >
                  <RouteList routes={area.routes} label={area.title} />
                </ErpSection>
              ))}
            </ErpStack>
          ))}
      </ErpStack>
    </ErpPage>
  );
}
