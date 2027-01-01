import { useMemo, useState, type FormEvent } from 'react';
import { SaveIcon, ShoppingBagIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  Notice,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { NumberBox } from '@erp/components/NumberBox';
import { RefPicker } from '@erp/components/RefPicker';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  ChoiceList,
  OpeningHoursField,
  PublicPageLink,
  type Choice,
} from '../components/OnlinePageFields';
import { ProductListField } from '../components/ProductListField';
import { errorText } from '../lib/errors';
import {
  draftOf,
  draftProblem,
  ORDER_PAYMENTS,
  orderingLink,
  type OnlineOrderPageDraft,
  type OnlineOrderPageSettings,
  type OrderPayment,
} from '../lib/onlineOrderPage';
import { loadPosCategories } from '../lib/posCatalogReads';

const MAX_CATEGORIES = 200;

/**
 * `/erp/pos/online-ordering`: the restaurant's own ordering page. It is closed
 * until switched on here; guests with the link order for collection or
 * delivery, and the tills accept the orders and take the money.
 */
export default function OnlineOrderingPage() {
  const toast = useToast();
  const currency = useErpCurrency();
  const page = useErpResource('fn:getOnlineOrderPage:', (signal) =>
    callErpFunction<OnlineOrderPageSettings>('getOnlineOrderPage', {}, signal),
  );
  const categories = useErpResource('entity:Category:online-ordering', (signal) =>
    loadPosCategories(MAX_CATEGORIES, signal),
  );
  const [changes, setChanges] = useState<Partial<OnlineOrderPageDraft>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [replacing, setReplacing] = useState(false);
  const dirty = Object.keys(changes).length > 0;
  const { prompt } = useUnsavedChanges(dirty);
  const categoryChoices = useMemo<readonly Choice[]>(
    () =>
      (categories.data?.items ?? []).map((row) => ({
        id: String(row.id),
        label: pickRecordLabel(row),
      })),
    [categories.data],
  );

  const saved = page.data;
  const draft: OnlineOrderPageDraft | null = saved ? { ...draftOf(saved), ...changes } : null;
  const set = <K extends keyof OnlineOrderPageDraft>(key: K, value: OnlineOrderPageDraft[K]) =>
    setChanges((prev) => ({ ...prev, [key]: value }));

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!draft || !saved || saving || !dirty) return;
    const problem = draftProblem(draft, saved.table_service);
    if (problem) {
      setError(problem);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const latest = await callErpFunction<OnlineOrderPageSettings>('saveOnlineOrderPage', draft);
      if (latest?.link)
        await page.mutateOptimistic(latest, async () => undefined, { revalidate: false });
      else page.reload();
      setChanges((current) =>
        Object.fromEntries(
          Object.entries(current).filter(
            ([key, value]) => value !== changes[key as keyof OnlineOrderPageDraft],
          ),
        ),
      );
      toast.push(draft.open ? 'Your ordering page is open.' : 'Ordering page saved.', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save the ordering page.'));
    } finally {
      setSaving(false);
    }
  };

  const replaceLink = async () => {
    if (!saved || saving) return;
    setSaving(true);
    try {
      const latest = await callErpFunction<OnlineOrderPageSettings>('replaceOnlineOrderLink', {});
      if (latest?.link)
        await page.mutateOptimistic(latest, async () => undefined, { revalidate: false });
      else page.reload();
      toast.push('The page has a new link. The old one no longer works.', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not make a new link.'), 'error');
    } finally {
      setSaving(false);
      setReplacing(false);
    }
  };

  return (
    <ErpPage
      size="default"
      icon={ShoppingBagIcon}
      eyebrow="Point of sale"
      title="Online ordering"
      description="A page of your own where guests order for collection or delivery. The orders arrive at your tills. Guests pay there, or on the page if you let them."
      actions={
        <RefreshButton loading={page.loading} onClick={page.reload} updatedAt={page.updatedAt} />
      }
    >
      {page.error && !page.data ? (
        <LoadFailed
          title="Could not load the ordering page."
          error={page.error}
          onRetry={page.reload}
        />
      ) : !saved || !draft ? (
        <Skeleton className="h-72 w-full max-w-3xl" />
      ) : (
        <ErpStack tight as="form" onSubmit={(e) => void save(e)} className="max-w-3xl">
          {page.data && page.lastError && (
            <RefreshFailed
              quiet
              what="the ordering page"
              error={page.lastError}
              onRetry={page.reload}
            />
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
          {!saved.table_service && (
            <Notice
              badge="Table service is off"
              badgeTone="warning"
              title="Online orders need table service"
              description="Your tills accept an online order by sending it to the kitchen. Turn on “Hospitality & KDS mode” first."
              actions={
                <ButtonLink to={erpModulePath('settings', 'pos')}>
                  Point of sale settings
                </ButtonLink>
              }
            />
          )}
          <ErpSection
            title="Your ordering page"
            description="Put the link on your site, in a message or on a printed card."
            padded
            stack
          >
            <ErpSwitch
              label="Take orders online"
              hint="Off: nobody can open the page, even with the link. Orders already sent stay at the tills."
              checked={draft.open}
              onChange={(next) => set('open', next)}
            />
            <PublicPageLink
              url={orderingLink(saved.link, window.location.origin)}
              live={
                saved.open &&
                saved.table_service &&
                (saved.payment !== 'online' || saved.pay_online_ready)
              }
              copyLabel="Copy the ordering link"
              onReplace={() => setReplacing(true)}
            />
          </ErpSection>

          <ErpSection
            title="Menu"
            description="Guests see the name, description and price of each product. Products without a price, and those that need an age check, a weight, or a serial or batch number, are left out."
            padded
            stack
          >
            {categories.error && !categories.data ? (
              <LoadFailed
                title="Could not load the categories."
                error={categories.error}
                onRetry={categories.reload}
              />
            ) : !categories.data ? (
              <Skeleton className="h-16 w-full" />
            ) : categoryChoices.length === 0 && draft.category_ids.length === 0 ? (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
                There are no categories yet. Add single products below.
              </p>
            ) : (
              <ChoiceList
                legend="Categories on the menu"
                options={categoryChoices}
                value={draft.category_ids}
                disabled={false}
                onChange={(next) => set('category_ids', next)}
              />
            )}
            <ProductListField
              label="Single products on the menu"
              hint="Besides the categories you ticked."
              name="menu_product"
              value={draft.product_ids}
              disabled={false}
              empty="No single products."
              onChange={(next) => set('product_ids', next)}
            />
            <ProductListField
              label="Sold out today"
              hint="Guests see them but cannot order them. The list clears at 4 a.m. in the company’s time zone."
              name="sold_out_product"
              value={draft.sold_out_ids}
              disabled={false}
              empty="Nothing is sold out."
              onChange={(next) => set('sold_out_ids', next)}
            />
          </ErpSection>

          <ErpSection title="Collection and delivery" padded stack>
            <ErpSwitch
              label="Collection"
              checked={draft.takeaway}
              onChange={(next) => set('takeaway', next)}
            />
            <ErpSwitch
              label="Delivery"
              checked={draft.delivery}
              onChange={(next) => set('delivery', next)}
            />
            {draft.delivery && (
              <Field
                label="Delivery fee"
                hint="A product of yours, added once to each delivery at its own price and tax. Leave it empty to deliver for free."
              >
                <RefPicker
                  entity="Product"
                  label="Delivery fee"
                  name="delivery_product_id"
                  value={draft.delivery_product_id}
                  allowCreate={false}
                  placeholder="No delivery fee"
                  filter={{ is_active: true }}
                  onChange={(id) => set('delivery_product_id', id)}
                />
              </Field>
            )}
          </ErpSection>

          <ErpSection title="How guests pay" padded stack>
            <PaymentChoice
              value={draft.payment}
              saved={saved.payment}
              ready={saved.pay_online_ready}
              onChange={(next) => set('payment', next)}
            />
          </ErpSection>

          <ErpSection
            title="Opening hours"
            description="When guests can order, in your company’s time zone. If you close after midnight, end the day at 00:00 and add the early hours to the next day."
            padded
          >
            <OpeningHoursField
              value={draft.hours}
              disabled={false}
              onChange={(next) => set('hours', next)}
            />
          </ErpSection>

          <ErpSection title="Orders" padded stack>
            <ErpGrid min="12rem">
              <Field label="Minutes to prepare" hint="The soonest an order for later can be ready.">
                <TextInput
                  placeholder="20"
                  type="number"
                  min="0"
                  max="600"
                  value={String(draft.prep_minutes)}
                  step="1"
                  onChange={(e) => set('prep_minutes', Number(e.target.value))}
                />
              </Field>
              <Field
                label={currency ? `Smallest order (${currency})` : 'Smallest order'}
                hint="Without the delivery fee. 0 for any order."
              >
                <NumberBox value={draft.min_order} onValue={(next) => set('min_order', next)} />
              </Field>
              <Field label="Branch" hint="Whose tills get the orders. Empty: every till.">
                <RefPicker
                  entity="Warehouse"
                  filter={{ is_active: true }}
                  label="Branch"
                  name="warehouse_id"
                  value={draft.warehouse_id}
                  allowCreate={false}
                  placeholder="Every till"
                  onChange={(id) => set('warehouse_id', id)}
                />
              </Field>
            </ErpGrid>
            <Field label="A word to your guests" hint="Shown at the top of the page.">
              <TextArea
                rows={3}
                maxLength={500}
                value={draft.message}
                placeholder="e.g. We deliver within 5 km."
                onChange={(e) => set('message', e.target.value)}
              />
            </Field>
          </ErpSection>

          <div className="flex flex-wrap items-center gap-2">
            <Btn
              type="submit"
              variant="primary"
              disabled={!dirty}
              loading={saving}
              icon={<SaveIcon aria-hidden="true" className="size-3.5" />}
            >
              Save
            </Btn>
            {dirty && (
              <Btn
                variant="quiet"
                disabled={saving}
                onClick={() => {
                  setChanges({});
                  setError(null);
                }}
              >
                Discard
              </Btn>
            )}
          </div>
        </ErpStack>
      )}
      <ConfirmDialog
        open={replacing}
        title="Give the page a new link?"
        body="The current link stops working at once, wherever you shared it. Orders already sent are kept, and guests can still follow their own."
        confirmLabel="Make a new link"
        cancelLabel="Keep this one"
        tone="primary"
        busy={saving}
        onConfirm={() => void replaceLink()}
        onClose={() => setReplacing(false)}
      />
      {prompt}
    </ErpPage>
  );
}

function PaymentChoice({
  value,
  saved,
  ready,
  onChange,
}: {
  readonly value: OrderPayment;
  readonly saved: OrderPayment;
  readonly ready: boolean;
  readonly onChange: (next: OrderPayment) => void;
}) {
  return (
    <>
      <div role="radiogroup" aria-label="How guests pay" className="flex flex-col gap-1.5">
        {ORDER_PAYMENTS.map((option) => {
          const offered = option.value === 'shop' || ready || option.value === saved;
          return (
            <button
              key={option.value}
              tabIndex={offered ? 0 : -1}
              type="button"
              role="radio"
              aria-checked={value === option.value}
              disabled={!offered}
              onClick={() => onChange(option.value)}
              className={cn(
                focusRing,
                chromeText.sm,
                'min-h-11 rounded-[var(--radius)] border px-3 py-2 text-start font-medium text-ink disabled:opacity-60',
                value === option.value
                  ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)]'
                  : 'border-border-control bg-control enabled:hover:border-[var(--eh-ink)]',
              )}
            >
              {option.label}
              <span className={cn(chromeText.xs, 'block font-normal text-ink3')}>
                {option.hint}
              </span>
            </button>
          );
        })}
      </div>
      {!ready && (
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          {saved === 'online'
            ? 'Your payment account cannot take payments for orders right now, so the page takes no orders. '
            : saved === 'choice'
              ? 'Your payment account cannot take payments for orders right now, so guests pay at the shop. '
              : 'To take payments on the page, connect your payment account and switch on “Let guests pay online orders on the page”. '}
          <ButtonLink to={erpModulePath('settings', 'online-payments')}>
            Online payment settings
          </ButtonLink>
        </p>
      )}
    </>
  );
}
