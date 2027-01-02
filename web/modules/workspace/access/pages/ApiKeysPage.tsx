import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { KeyRoundIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  EmptyState,
  EmptyStatePresentational,
  INPUT_CLS,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompanyId } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { isKeyExpired, listApiKeys, revokeApiKey, rollApiKey, type ApiKey } from '../lib/api';
import { CopyValue } from '../components/CopyValue';
import { CreateKeyForm, type CreateKeyTab, type CreateKeyTabSummary } from './CreateKeyForm';
import { scopeLabels } from '../lib/apiKeyAreas';
import { API_KEY_SORTS, sortApiKeys, type ApiKeySort } from '../lib/apiKeySort';
import { errorText } from '../lib/format';
import { When } from '../components/When';

const LIST_LABEL = 'API keys';
const EXPIRY_WINDOW = 30 * 86_400_000;

function expiring(key: ApiKey) {
  const remaining = Date.parse(key.expiresAt) - Date.now();
  return remaining > 0 && remaining <= EXPIRY_WINDOW;
}

type SheetState =
  | { readonly kind: 'closed' }
  | { readonly kind: 'create' }
  | { readonly kind: 'secret'; readonly name: string; readonly secret: string };

type Pending = { readonly kind: 'revoke' | 'roll'; readonly key: ApiKey } | null;

/**
 * Access → API keys: the company's keys for programmatic access. A new or
 * rotated key's secret is shown once, in a sheet with Copy; only its prefix is
 * stored after that. The table's order lives in the URL (`?sort=`); `n` opens
 * a new key.
 */
export default function ApiKeysPage() {
  const companyId = useErpCompanyId();
  return <CompanyKeys key={companyId} companyId={companyId} />;
}

function CompanyKeys({ companyId }: { readonly companyId: string | undefined }) {
  const toast = useToast();
  const can = useErpCan();
  const formId = useId();
  const [sheet, setSheet] = useState<SheetState>({ kind: 'closed' });
  const [creating, setCreating] = useState(false);
  const [draftDirty, setDraftDirty] = useState(false);
  const [keySummary, setKeySummary] = useState<CreateKeyTabSummary>({
    detailsReady: false,
    detailsErr: false,
    scopeCount: 1,
    scopesErr: false,
  });
  const keyTabIds = useMemo<readonly CreateKeyTab[]>(() => ['details', 'permissions'], []);
  const keyTabs = useDialogTabs(keyTabIds, { resetKey: sheet.kind });
  const [pending, setPending] = useState<Pending>(null);
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const [sort, setSort] = useQueryParam<ApiKeySort | ''>('sort', '', { allowed: API_KEY_SORTS });
  const { guard, prompt } = useUnsavedChanges(sheet.kind === 'create' && draftDirty);
  const closeSheet = () =>
    guard(() => {
      setDraftDirty(false);
      setSheet({ kind: 'closed' });
    });

  const [showExpired, setShowExpired] = useScreenPref<boolean>('showExpired', true);
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState('');
  const searchRef = useRef<HTMLInputElement>(null);

  const keys = useReviewResource(
    companyId && can('apikey:view') ? 'access:api-keys' : null,
    (signal) => listApiKeys(companyId ?? '', signal),
  );
  const all = useMemo(() => keys.data ?? [], [keys.data]);
  const expiredCount = useMemo(() => all.filter(isKeyExpired).length, [all]);
  const readError = keys.lastError ?? keys.error;
  const ready = Boolean(companyId && keys.data && !keys.loading && !readError);
  const canCreate = ready && can('apikey:create');
  const canRevoke = ready && can('apikey:delete');
  const validPending =
    pending &&
    all.includes(pending.key) &&
    (pending.kind === 'revoke' ? canRevoke : canCreate && !isKeyExpired(pending.key));
  useEffect(() => {
    if (pending && !validPending) setPending(null);
  }, [pending, validPending]);
  const rows = useMemo(() => {
    const matches = matchTerms(search);
    return sortApiKeys(
      all.filter(
        (key) =>
          (showExpired || !isKeyExpired(key)) &&
          (filter !== 'expiring' || expiring(key)) &&
          (filter !== 'unused' || !key.lastUsedAt) &&
          (filter !== 'permanent' || !key.expiresAt) &&
          matches(key.name, key.prefix, ...key.scopes, ...scopeLabels(key.scopes)),
      ),
      sort,
    );
  }, [all, showExpired, sort, search, filter]);
  const filtering = search.trim() !== '' || filter !== '';
  const listRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(listRef);

  const act = async () => {
    if (!pending || !companyId || !validPending || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    try {
      if (pending.kind === 'revoke') {
        await revokeApiKey(companyId, pending.key.id);
        rescue();
        toast.push(`${pending.key.name} is revoked`, 'success');
      } else {
        const secret = await rollApiKey(companyId, pending.key.id);
        setSheet({ kind: 'secret', name: pending.key.name, secret });
      }
      invalidateErpResources('access:api-keys');
      setPending(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not change the key.'), 'error');
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  const firstVisit = keys.data !== undefined && !readError && all.length === 0;
  const openCreate = () => setSheet({ kind: 'create' });

  const columns: DataTableColumn<ApiKey>[] = [
    {
      key: 'name',
      header: 'Name',
      sortable: true,
      wrap: true,
      render: (key) => <span className="font-medium wrap-anywhere text-ink">{key.name}</span>,
    },
    {
      key: 'prefix',
      header: 'Key',
      render: (key) => <span className="font-mono text-ink2">{key.prefix || '—'}…</span>,
    },
    {
      key: 'scopes',
      header: 'Access',
      render: (key) => (
        <span className="flex flex-wrap gap-1">
          {scopeLabels(key.scopes).map((label) => (
            <Chip key={label} icon={null}>
              {label}
            </Chip>
          ))}
        </span>
      ),
    },
    {
      key: 'limit',
      header: 'Requests a minute',
      render: (key) =>
        key.perMinute > 0 ? (
          <span className="tabular-nums">{formatCount(key.perMinute)}</span>
        ) : (
          <span className="text-ink3">Server limit</span>
        ),
    },
    {
      key: 'used',
      header: 'Last used',
      sortable: true,
      render: (key) => <When value={key.lastUsedAt} show="relative" empty="Never" />,
    },
    {
      key: 'expires',
      header: 'Expires',
      sortable: true,
      render: (key) => <When value={key.expiresAt} empty="Never" />,
    },
    {
      key: 'status',
      header: 'Status',
      render: (key) => (
        <Chip tone={isKeyExpired(key) ? 'bad' : expiring(key) ? 'warn' : 'good'} icon={null}>
          {isKeyExpired(key) ? 'Expired' : expiring(key) ? 'Expiring soon' : 'Active'}
        </Chip>
      ),
    },
    {
      key: '__actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (key) => (
        <span className="inline-flex justify-end gap-1">
          {canCreate && !isKeyExpired(key) && (
            <Btn
              size="xs"
              aria-label={`Rotate ${key.name}`}
              onClick={() => setPending({ kind: 'roll', key })}
            >
              Rotate
            </Btn>
          )}
          {canRevoke && (
            <Btn
              size="xs"
              variant="danger"
              aria-label={`Revoke ${key.name}`}
              onClick={() => setPending({ kind: 'revoke', key })}
            >
              Revoke
            </Btn>
          )}
        </span>
      ),
    },
  ];

  return (
    <ErpPage
      size="default"
      icon={KeyRoundIcon}
      eyebrow="People and access"
      title="API keys"
      description="Keys that let other systems read and write this company’s data."
      actions={
        <RefreshButton loading={keys.loading} onClick={keys.reload} updatedAt={keys.updatedAt} />
      }
    >
      {!companyId ? (
        <EmptyState
          icon={<KeyRoundIcon />}
          title="Choose a company"
          hint="API keys belong to one company. Open the workspace with a company first."
        />
      ) : (
        <ErpStack tight>
          <ErpToolbar
            label="API key options"
            start={
              <>
                <SearchField
                  label="Search API keys"
                  placeholder="Search API keys"
                  inputRef={searchRef}
                  value={search}
                  onChange={setSearch}
                  onClear={() => setSearch('')}
                />
                <select
                  aria-label="Filter API keys"
                  className={cn(INPUT_CLS, 'erp-select max-w-full')}
                  value={filter}
                  onChange={(event) => setFilter(event.target.value)}
                >
                  <option value="">All keys</option>
                  <option value="expiring">Expires within 30 days</option>
                  <option value="unused">Never used</option>
                  <option value="permanent">No expiry</option>
                </select>
              </>
            }
            end={
              <>
                <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')} aria-live="polite">
                  {keys.data
                    ? `${countOf(rows.length, 'key')}${
                        expiredCount > 0 && !filtering
                          ? ` · ${formatCount(expiredCount)} expired`
                          : ''
                      }`
                    : ''}
                </p>
                <ErpSwitch
                  checked={showExpired}
                  onChange={setShowExpired}
                  label="Show expired keys"
                  disabled={expiredCount === 0}
                />
                {canCreate && !firstVisit && <NewButton noun="key" onClick={openCreate} />}
              </>
            }
          />
          {readError && (
            <LoadFailed title="API keys could not load" error={readError} onRetry={keys.reload} />
          )}
          {(keys.data || !keys.error) && (
            <div ref={listRef} className="erp-stacked-records">
              {firstVisit ? (
                <EmptyStatePresentational
                  icon={KeyRoundIcon}
                  title={canCreate ? 'Create your first API key' : 'No API keys yet'}
                  description="Each system that connects to this company reads and writes its data with its own key."
                >
                  {canCreate && <NewButton noun="key" onClick={openCreate} />}
                </EmptyStatePresentational>
              ) : (
                <DataTable
                  label={LIST_LABEL}
                  columns={columns}
                  rows={rows}
                  rowKey={(key) => key.id}
                  loading={keys.loading}
                  failed={Boolean(keys.error)}
                  sort={sort || undefined}
                  onSort={(next) => setSort((next ?? '') as ApiKeySort | '')}
                  empty={
                    filtering
                      ? noMatchesEmpty({
                          title: 'No matching API keys',
                          hint:
                            !showExpired && expiredCount > 0
                              ? 'Try showing expired keys or clear the search.'
                              : 'Try a different name, prefix or permission.',
                          clearLabel: 'Clear key search',
                          onClear: () => {
                            setSearch('');
                            setFilter('');
                          },
                          focusAfterClear: searchRef,
                        })
                      : {
                          icon: <KeyRoundIcon />,
                          title: 'Every key has expired',
                          hint: 'Show expired keys to revoke them.',
                          action: (
                            <Btn variant="quiet" onClick={() => setShowExpired(true)}>
                              Show expired keys
                            </Btn>
                          ),
                        }
                  }
                />
              )}
            </div>
          )}
        </ErpStack>
      )}

      <Sheet
        size="lg"
        open={sheet.kind !== 'closed'}
        onClose={creating ? () => undefined : closeSheet}
        title={sheet.kind === 'secret' ? `Copy the key for ${sheet.name}` : 'New API key'}
        subtitle={sheet.kind === 'secret' ? 'Shown once' : 'For one system that connects here'}
        scrollResetKey={sheet.kind === 'create' ? keyTabs.activeTab : undefined}
        tabs={
          sheet.kind === 'create' ? (
            <DialogStepTabs
              idPrefix={formId}
              surface="overlay"
              aria-label="API key sections"
              items={
                [
                  {
                    id: 'details',
                    label: 'Key & Limits',
                    description: keySummary.detailsErr
                      ? 'Check fields'
                      : keySummary.detailsReady
                        ? 'Ready'
                        : 'Name required',
                    status: keySummary.detailsErr
                      ? 'error'
                      : keySummary.detailsReady
                        ? 'complete'
                        : 'pending',
                  },
                  {
                    id: 'permissions',
                    label: 'Permissions',
                    description: keySummary.scopesErr
                      ? '1 error'
                      : `${keySummary.scopeCount} selected`,
                    status: keySummary.scopesErr
                      ? 'error'
                      : keySummary.scopeCount > 0
                        ? 'complete'
                        : 'pending',
                  },
                ] satisfies readonly DialogStepTabItem<CreateKeyTab>[]
              }
              value={keyTabs.activeTab}
              onChange={keyTabs.setActiveTab}
            />
          ) : undefined
        }
        shortcutHint={sheet.kind === 'create' ? null : undefined}
        footer={
          sheet.kind === 'secret' ? (
            <Btn variant="primary" onClick={() => setSheet({ kind: 'closed' })}>
              Done
            </Btn>
          ) : (
            <DialogStepFooter
              stepIndex={keyTabs.stepIndex}
              stepCount={keyTabs.stepCount}
              nextStepLabel={keyTabs.nextTabId === 'permissions' ? 'Permissions' : undefined}
              onBack={keyTabs.goBack}
              onNext={keyTabs.goNext}
              onCancel={closeSheet}
              formId={formId}
              submitLabel="Create key"
              submitDisabled={!canCreate}
              submitting={creating}
              allowEarlySubmit={canCreate && keySummary.detailsReady && keySummary.scopeCount > 0}
            />
          )
        }
      >
        {sheet.kind === 'secret' ? (
          <div className={cn(chromeText.sm, 'flex flex-col gap-3 text-ink2')}>
            <p>
              Copy this key now and keep it somewhere safe. You will not see it again: if it is
              lost, rotate the key for a new one.
            </p>
            <CopyValue label="API key" value={sheet.secret} />
          </div>
        ) : sheet.kind === 'create' && companyId && can('apikey:create') ? (
          <CreateKeyForm
            formId={formId}
            companyId={companyId}
            activeTab={keyTabs.activeTab}
            onJumpTab={keyTabs.setActiveTab}
            onSummaryChange={setKeySummary}
            onBusy={setCreating}
            onDirtyChange={setDraftDirty}
            onCreated={(name, secret) => {
              setDraftDirty(false);
              setSheet({ kind: 'secret', name, secret });
            }}
          />
        ) : null}
      </Sheet>
      {prompt}

      <ConfirmDialog
        open={Boolean(validPending)}
        title={pending?.kind === 'roll' ? 'Rotate this key?' : 'Revoke this key?'}
        body={
          pending?.kind === 'roll'
            ? `${pending.key.name} gets a new secret and the old one stops working at once. Anything using it needs the new key.`
            : `${pending?.key.name ?? 'The key'} stops working at once. This cannot be undone.`
        }
        confirmLabel={pending?.kind === 'roll' ? 'Rotate' : 'Revoke'}
        busy={busy}
        onConfirm={() => void act()}
        onClose={() => setPending(null)}
      />
    </ErpPage>
  );
}
