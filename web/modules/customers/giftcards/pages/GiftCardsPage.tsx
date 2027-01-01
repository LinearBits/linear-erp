import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { currentSessionScope } from '@erp-platform/api/session';
import {
  GiftIcon,
  LayoutGridIcon,
  ScrollTextIcon,
  ShoppingCartIcon,
  Table2Icon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyStatePresentational, Pager, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, showingOf } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { LoadFailed as SectionFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { useListCursor } from '@erp/components/pageKeys';
import {
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  SplitView,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { BalanceCheck } from '../components/BalanceCheck';
import { CardFigures } from '../components/CardFigures';
import { CardPageControls } from '../components/CardPageControls';
import { cardColumns } from '../components/cardColumns';
import { CardTiles, type CardsEmpty } from '../components/CardTiles';
import { FundSheet, type FundTarget } from '../components/FundSheet';
import { CardSheet, PinSheet } from '../components/GiftCardSheets';
import { RecognizeExpiredButton } from '../components/RecognizeExpiredButton';
import { ReplaceCardSheet } from '../components/ReplaceCardSheet';
import {
  cardsOnPage,
  errorText,
  GIFT_CARD_STATUSES,
  knownBalance,
  pageBalances,
  sameCardSnapshot,
} from '../lib/giftCards';
import {
  cancelGiftCard,
  CARDS_PAGE_SIZE,
  invalidateGiftCards,
  resetGiftCardPin,
  useGiftCard,
  useGiftCardFigures,
  useGiftCardPage,
} from '../lib/giftCardsApi';

type Reveal = {
  readonly recordId: string;
  readonly scope: string;
  readonly title: string;
  readonly cardNumber: string;
  readonly pin: string;
  readonly pinWithheld?: boolean;
};

type CardAction = { readonly kind: 'cancel' | 'pin' | 'replace'; readonly card: ErpRecord };

type CardsView = 'table' | 'cards';
const VIEWS: readonly ViewToggleOption<CardsView>[] = [
  { value: 'table', label: 'Table', icon: Table2Icon },
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
];
const VIEW_MODES = VIEWS.map((view) => view.value);
const STATUS_OPTIONS = [
  { value: '', label: 'All' },
  ...GIFT_CARD_STATUSES.map((s) => ({ value: s.value, label: s.label, tone: s.tone })),
];

/**
 * `/erp/giftcards`: gift cards (linear-erp `GiftCards`): what is still owed
 * on cards, a balance check, issuing a funded card (its PIN shown once), and
 * per card top up, PIN reset, replacement (a card that still holds money),
 * and cancel (one that holds none); and recognising expired balances as income.
 */
export default function GiftCardsPage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const [status, setStatus] = useQueryParam('status', '');
  const [pageParam, setPage] = useQueryParam('page', '');
  const [recordId, setRecord] = useQueryParam('record', '');
  const [search, setSearch, typed] = useQueryText('q', { resets: ['page'] });
  const [order, setOrder] = useQueryParam('order', '');
  const [filterParam, setFilter] = useQueryParam('pageFilter', '');
  const filter = ['funded', 'expiring', 'expired'].includes(filterParam) ? filterParam : '';
  const sort = order === 'oldest' ? 'issued_date' : '-issued_date';
  const page = Number.isSafeInteger(Number(pageParam)) ? Math.max(0, Number(pageParam)) : 0;
  const q = typed.trim();
  const scope = currentSessionScope();
  const token = useMemo(() => ({}), [recordId, scope]);
  const active = useRef<object | null>(null);
  const submitting = useRef(false);
  const [fund, setFund] = useState<FundTarget | null>(null);
  const [issued, setReveal] = useState<Reveal | null>(null);
  const reveal = issued?.recordId === recordId && issued.scope === scope ? issued : null;
  const [action, setAction] = useState<CardAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [view, setView] = useViewMode<CardsView>(VIEW_MODES, 'table');
  const [showDates, setShowDates] = useScreenPref<boolean>('cards:dates', true);
  const mayIssue = can('gift_cards:create');

  const figures = useGiftCardFigures(`${localIsoDay().slice(0, 7)}-01`);
  const list = useGiftCardPage(status, q, page, sort);
  const allRows = list.data?.items ?? [];
  const rows = cardsOnPage(allRows, filter);
  const refreshError = list.error ?? list.lastError;
  const listed = allRows.find((r) => r.id === recordId);
  const opened = useGiftCard(recordId);
  const card = opened.data?.id === recordId ? opened.data : (listed ?? null);
  const stale = Boolean(
    opened.loading ||
    opened.error ||
    opened.lastError ||
    (opened.data && opened.data.id !== recordId) ||
    (!opened.data && refreshError) ||
    (card && knownBalance(card) === null),
  );
  const mayEdit = can('gift_cards:edit');
  const validAction = action && card && !stale && mayEdit && sameCardSnapshot(action.card, card);
  const confirm = validAction ? action.kind : null;
  const [knownTotal, setKnownTotal] = useState({ scope, q, status, total: 0 });
  if (
    list.data &&
    (knownTotal.scope !== scope ||
      knownTotal.q !== q ||
      knownTotal.status !== status ||
      list.data.total !== knownTotal.total)
  ) {
    setKnownTotal({ scope, q, status, total: list.data.total });
  }
  const total =
    list.data?.total ??
    (knownTotal.scope === scope && knownTotal.q === q && knownTotal.status === status
      ? knownTotal.total
      : 0);
  const balances = refreshError || list.loading ? null : pageBalances(rows, currency);
  const position = rows.findIndex((row) => row.id === recordId);
  const pageCount = Math.ceil(total / CARDS_PAGE_SIZE);
  const lastPage = Math.max(0, pageCount - 1);
  const pastEnd = list.data !== undefined && !list.loading && !list.error && page > lastPage;
  const columns = useMemo(() => cardColumns(currency, showDates), [currency, showDates]);
  const filtered = Boolean(q || status || filter);
  const noMatches =
    filtered && list.data !== undefined && rows.length === 0 && !list.error && !pastEnd;
  const firstVisit = !filtered && list.data?.total === 0 && !list.error;
  const issue = () => setFund({ kind: 'issue' });
  const issueButton = mayIssue && <NewButton label="Issue gift card" onClick={issue} />;
  const pickStatus = (next: string) => {
    setStatus(next || null, { push: next !== status, resets: ['page'] });
  };
  const clearFilters = () => {
    setSearch('');
    setStatus(null);
    setFilter(null);
    setPage(null);
  };
  const empty: CardsEmpty = {
    icon: <GiftIcon />,
    title: 'No gift cards to show',
    hint: 'Cards show here once one is issued or sold at the till.',
  };
  const openCard = (cardId: string) => setRecord(cardId || null);
  const cursor = useListCursor(rows, (r) => String(r.id ?? ''), {
    onOpen: (r) => openCard(String(r.id ?? '')),
  });

  useEffect(() => {
    if (pastEnd) setPage(lastPage > 0 ? String(lastPage) : null);
  }, [pastEnd, lastPage, setPage]);

  useLayoutEffect(() => {
    active.current = token;
    setAction(null);
    setFund(null);
    setReveal((previous) =>
      previous?.recordId === recordId && previous.scope === scope ? previous : null,
    );
    return () => {
      active.current = null;
    };
  }, [recordId, scope, token]);

  useEffect(() => {
    if (action && !validAction && !busy) {
      setAction(null);
      toast.push('The card changed. Review its latest details before continuing.', 'info');
    }
  }, [action, validAction, busy, toast]);

  const runAction = async () => {
    if (!action || !validAction || submitting.current || scope !== currentSessionScope()) return;
    const target = action.card;
    submitting.current = true;
    setBusy(true);
    try {
      if (action.kind === 'pin') {
        const pin = await resetGiftCardPin(recordId);
        if (active.current !== token || scope !== currentSessionScope()) return;
        setReveal({
          recordId,
          scope,
          title: 'New PIN',
          cardNumber: String(target['card_number'] ?? ''),
          pin,
        });
      } else {
        const version = target['updated_at'];
        await cancelGiftCard(recordId, typeof version === 'string' ? version : undefined);
        if (scope !== currentSessionScope()) return;
        invalidateGiftCards();
        if (active.current !== token) return;
        toast.push('Gift card cancelled', 'success');
      }
      setAction(null);
    } catch (err) {
      if (scope !== currentSessionScope()) return;
      if (active.current === token)
        toast.push(
          errorText(
            err,
            action.kind === 'pin' ? 'The PIN was not reset.' : 'The card was not cancelled.',
          ),
          'error',
        );
      // A conflict means the card holds money now (topped up meanwhile): read
      // it again so the sheet offers a replacement instead.
      if ((err as { status?: unknown } | null)?.status === 409) {
        invalidateGiftCards();
        if (active.current === token) setAction(null);
      }
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  const isCurrent = () => active.current === token && scope === currentSessionScope();
  const funding = fund?.kind === 'topup' && fund.card.id !== recordId ? null : fund;
  return (
    <ErpPage
      size="large"
      icon={GiftIcon}
      eyebrow="Gift cards"
      title="Gift cards"
      description="Cards sold or given, what is still owed on them, and every top up. A card’s value moves only through its ledger."
      actions={
        <>
          <LogicFlowButton target={{ kind: 'rule', id: 'promotions.gift_card.rules', title: 'Gift card rules' }}>Gift card rules flow</LogicFlowButton>
          <ButtonLink
            to={erpModulePath('giftcards', 'ledger')}
            variant="quiet"
            icon={<ScrollTextIcon aria-hidden="true" className="size-3.5" />}
          >
            Ledger
          </ButtonLink>
          <RefreshButton
            loading={list.loading || figures.loading}
            updatedAt={[list.updatedAt, figures.updatedAt]}
            onClick={() => {
              list.reload();
              figures.reload();
            }}
          />
          {figures.data && (
            <RecognizeExpiredButton
              key={scope}
              canRecognizeBreakage={figures.data.canRecognizeBreakage}
              expiredValue={figures.data.expiredValue}
              expiredCards={figures.data.expiredCards}
              currency={figures.data.currency || currency}
              stale={Boolean(figures.error || figures.lastError || figures.loading)}
            />
          )}
        </>
      }
    >
      <ErpStack>
        {recordId && !card && opened.error && (
          <SectionFailed
            title="Could not load that card."
            error={opened.error}
            onRetry={opened.reload}
            action={
              <Btn variant="ghost" onClick={() => setRecord(null)}>
                Dismiss
              </Btn>
            }
          />
        )}

        <StudioQuickActions
          label="Gift card shortcuts"
          actions={
            [
              ...(mayIssue
                ? [
                    {
                      id: 'issue',
                      label: 'Issue gift card',
                      icon: GiftIcon,
                      onClick: issue,
                      primary: true,
                    },
                  ]
                : []),
              {
                id: 'ledger',
                label: 'Gift card ledger',
                icon: ScrollTextIcon,
                to: erpModulePath('giftcards', 'ledger'),
              },
              ...(can('sale:create')
                ? [
                    {
                      id: 'till',
                      label: 'Sell at till',
                      icon: ShoppingCartIcon,
                      to: erpModulePath('pos', 'sell'),
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
        <CardFigures figures={figures} currency={figures.data?.currency || currency} />

        <SplitView
          inspectorTitle="Check a balance"
          inspectorPrint="hide"
          prefKey="balance-check"
          inspector={<BalanceCheck currency={currency} onOpen={openCard} />}
        >
          <ErpStack tight>
            <ErpToolbar
              label="Card filters"
              sticky
              print="params"
              start={
                <>
                  <SearchField
                    label="Search cards"
                    placeholder="Card number or customer"
                    printLabel="Search"
                    value={search}
                    onChange={setSearch}
                    onClear={() => setSearch('')}
                    slashFocus
                    className="w-full max-w-xs"
                  />
                  <Segments<string>
                    label="Status"
                    value={status}
                    onChange={pickStatus}
                    options={STATUS_OPTIONS}
                  />
                </>
              }
              end={
                <>
                  <CardPageControls
                    order={order}
                    filter={filter}
                    onOrder={(value) => setOrder(value || null, { push: true, resets: ['page'] })}
                    onFilter={(value) => setFilter(value || null, { push: true })}
                  />
                  <ErpSwitch
                    label="Show dates"
                    checked={showDates}
                    onChange={setShowDates}
                    data-print="hide"
                  />
                  <ViewToggle label="Card layout" options={VIEWS} value={view} onChange={setView} />
                  {!firstVisit && issueButton}
                </>
              }
            />

            {refreshError && rows.length > 0 && (
              <LoadFailed quiet what="gift cards" error={refreshError} onRetry={list.reload} />
            )}
            <ErpSection
              id="cards"
              title="Cards"
              icon={GiftIcon}
              count={filter ? rows.length : list.data?.total}
              collapsible={false}
              landmark
              padded={view === 'cards' || noMatches || firstVisit}
              resetKeys={[status, q, page, view, sort, filter]}
            >
              {list.error && rows.length === 0 ? (
                <SectionFailed
                  title="Could not load gift cards."
                  error={list.error}
                  onRetry={list.reload}
                  bare
                />
              ) : noMatches ? (
                <NoMatches
                  title={
                    filter
                      ? 'No matching cards on this page'
                      : q
                        ? `No cards match “${q}”`
                        : 'No cards match'
                  }
                  hint={
                    filter
                      ? 'Try another page or change the page filter.'
                      : 'Try another search or status.'
                  }
                  onClear={clearFilters}
                  bare
                />
              ) : firstVisit ? (
                <EmptyStatePresentational
                  icon={GiftIcon}
                  title={mayIssue ? 'Issue your first gift card' : 'No gift cards yet'}
                  description={
                    mayIssue
                      ? 'Issue a card here or sell one at the till, then follow what is still owed on it.'
                      : 'Cards show here once one is issued or sold at the till.'
                  }
                >
                  {issueButton}
                </EmptyStatePresentational>
              ) : view === 'cards' ? (
                <CardTiles
                  rows={rows}
                  currency={currency}
                  loading={list.loading || pastEnd}
                  empty={empty}
                  showDates={showDates}
                  rowProps={cursor.rowProps}
                  onOpen={(r) => openCard(String(r.id ?? ''))}
                />
              ) : (
                <DataTable
                  label="Gift cards"
                  columns={columns}
                  rows={rows}
                  rowKey={(r, i) => String(r.id ?? i)}
                  loading={list.loading || pastEnd}
                  activeKey={cursor.activeKey}
                  onRowActivate={(r) => openCard(String(r.id ?? ''))}
                  empty={empty}
                />
              )}
            </ErpSection>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p role="status" className={cn(chromeText.xs, 'min-w-0 text-ink3')}>
                {filter
                  ? `${rows.length} of ${allRows.length} cards on this page`
                  : rows.length > 0
                    ? showingOf(rows.length, total, 'gift card')
                    : ''}
              </p>
              {balances?.length ? (
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Shown balances:{' '}
                  {balances
                    .map(({ currency: code, amount }) => formatMoney(amount, code))
                    .join(' · ')}
                </p>
              ) : null}
              {pageCount > 1 && (
                <Pager
                  page={Math.min(page, pageCount - 1)}
                  pageCount={pageCount}
                  onPageChange={(next) => setPage(next ? String(next) : null)}
                  label="Gift card pages"
                />
              )}
            </div>
          </ErpStack>
        </SplitView>
      </ErpStack>

      {recordId && action && confirm === 'replace' && !reveal && (
        <ReplaceCardSheet
          key={recordId}
          card={action.card}
          currency={currency}
          onClose={() => setAction(null)}
          onReplaced={(replacement) => {
            if (scope !== currentSessionScope()) return;
            invalidateGiftCards();
            if (!isCurrent()) return;
            setAction(null);
            toast.push(
              `${replacement.replacedCardNumber || 'The old card'} is cancelled; its balance is on ${replacement.cardNumber}`,
              'success',
            );
            setRecord(replacement.id || null);
            setReveal({
              recordId: replacement.id,
              scope,
              title: 'Replacement card',
              cardNumber: replacement.cardNumber,
              pin: replacement.pin,
            });
          }}
        />
      )}
      {recordId && card && !funding && !reveal && confirm !== 'replace' && (
        <CardSheet
          key={recordId}
          card={card}
          currency={currency}
          busy={busy || stale}
          stale={stale}
          onRefresh={opened.reload}
          onPrevious={
            position > 0 ? () => openCard(String(rows[position - 1]?.id ?? '')) : undefined
          }
          onNext={
            position >= 0 && position < rows.length - 1
              ? () => openCard(String(rows[position + 1]?.id ?? ''))
              : undefined
          }
          onClose={() => setRecord(null)}
          onTopUp={() => setFund({ kind: 'topup', card })}
          onResetPin={() => setAction({ kind: 'pin', card })}
          onCancelCard={() => setAction({ kind: 'cancel', card })}
          onReplaceCard={() => setAction({ kind: 'replace', card })}
        />
      )}
      {funding && (
        <FundSheet
          key={recordId}
          target={funding}
          currency={currency}
          onClose={() => {
            if (isCurrent()) setFund(null);
          }}
          onIssued={(issued) => {
            if (!isCurrent()) return;
            setFund(null);
            setReveal({
              recordId,
              scope,
              title: 'Gift card issued',
              cardNumber: issued.cardNumber,
              pin: issued.pin,
              pinWithheld: issued.pinWithheld,
            });
          }}
        />
      )}
      {reveal && (
        <PinSheet
          title={reveal.title}
          cardNumber={reveal.cardNumber}
          pin={reveal.pin}
          pinWithheld={reveal.pinWithheld}
          onClose={() => setReveal(null)}
        />
      )}
      <ConfirmDialog
        open={confirm === 'pin'}
        title="Reset this card’s PIN?"
        body="The current PIN stops working at once. The new PIN is shown only once, so have the customer ready to take it."
        confirmLabel="Reset PIN"
        busy={busy}
        onConfirm={() => void runAction()}
        onClose={() => setAction(null)}
      />
      <ConfirmDialog
        open={confirm === 'cancel'}
        title="Cancel this gift card?"
        body="A cancelled card can no longer be redeemed or topped up, and it cannot be reactivated."
        confirmLabel="Cancel card"
        cancelLabel="Keep card"
        busy={busy}
        onConfirm={() => void runAction()}
        onClose={() => setAction(null)}
      />
    </ErpPage>
  );
}
