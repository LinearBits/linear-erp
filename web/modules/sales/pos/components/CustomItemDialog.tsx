import { useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { MinusIcon, PlusCircleIcon, PlusIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogTemplateRail,
  Field,
  focusRing,
  TextInput,
  type DialogTemplateItem,
} from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { customCartLine, type CartLine } from '../lib/cart';
import { currencyDecimals, parseAmount } from '../lib/checkout';

interface CustomItemTemplate extends DialogTemplateItem {
  readonly taxable: boolean;
  readonly note?: string | undefined;
}

const CUSTOM_ITEM_TEMPLATES: readonly CustomItemTemplate[] = [
  {
    id: 'delivery-fee',
    title: 'Delivery fee',
    badge: 'Delivery',
    badgeTone: 'accent',
    category: 'Delivery',
    meta: 'Taxable',
    taxable: true,
    description: 'Courier, local drop-off, or same-day shipping.',
    keywords: ['shipping', 'courier', 'postage', 'drop-off', 'fulfillment'],
  },
  {
    id: 'gift-wrap',
    title: 'Gift wrap',
    badge: 'Wrap',
    badgeTone: 'default',
    category: 'Packing',
    meta: 'Taxable',
    taxable: true,
    description: 'Box, ribbon, tissue paper, or gift bag.',
    keywords: ['ribbon', 'bag', 'present', 'box', 'packaging'],
  },
  {
    id: 'alteration',
    title: 'Alteration',
    badge: 'Tailor',
    badgeTone: 'good',
    category: 'Services',
    meta: 'Taxable',
    taxable: true,
    description: 'Hemming, resizing, or garment fitting work.',
    keywords: ['hem', 'tailor', 'resize', 'sewing', 'fitting'],
  },
  {
    id: 'service-fee',
    title: 'Service fee',
    badge: 'Service',
    badgeTone: 'good',
    category: 'Services',
    meta: 'Taxable',
    taxable: true,
    description: 'Handling, setup, or ad-hoc counter service.',
    keywords: ['labor', 'handling', 'setup', 'counter'],
  },
  {
    id: 'misc-item',
    title: 'Misc item',
    badge: 'Misc',
    badgeTone: 'muted',
    category: 'Other',
    meta: 'Taxable',
    taxable: true,
    description: 'Unlisted or open-price merchandise item.',
    keywords: ['general', 'open', 'manual', 'ad-hoc'],
  },
  {
    id: 'express-rush-fee',
    title: 'Express rush fee',
    badge: 'Rush',
    badgeTone: 'accent',
    category: 'Delivery',
    meta: 'Taxable',
    taxable: true,
    description: 'Priority same-day prep or urgent turnaround.',
    keywords: ['urgent', 'priority', 'express', 'fast', 'fulfillment'],
  },
  {
    id: 'packaging-bag',
    title: 'Packaging & bag',
    badge: 'Pack',
    badgeTone: 'default',
    category: 'Packing',
    meta: 'Taxable',
    taxable: true,
    description: 'Extra carrier bag, cooler sleeve, or carton.',
    keywords: ['bag', 'box', 'carton', 'tote', 'packaging'],
  },
  {
    id: 'installation-assembly',
    title: 'Installation / assembly',
    badge: 'Install',
    badgeTone: 'good',
    category: 'Services',
    meta: 'Taxable',
    taxable: true,
    description: 'On-site setup, mounting, or assembly.',
    keywords: ['mount', 'setup', 'build', 'fit'],
  },
  {
    id: 'repair-maintenance',
    title: 'Repair & maintenance',
    badge: 'Repair',
    badgeTone: 'good',
    category: 'Services',
    meta: 'Taxable',
    taxable: true,
    description: 'Bench fix, tune-up, or spare part labor.',
    keywords: ['fix', 'part', 'maintenance'],
  },
  {
    id: 'customer-deposit',
    title: 'Customer deposit',
    badge: 'Deposit',
    badgeTone: 'muted',
    category: 'Other',
    meta: 'Tax-free',
    taxable: false,
    note: 'Applied to final balance',
    description: 'Non-taxable advance deposit held on order.',
    keywords: ['advance', 'hold', 'prepay', 'down payment', 'exempt'],
  },
  {
    id: 'donation',
    title: 'Donation',
    badge: 'Exempt',
    badgeTone: 'muted',
    category: 'Other',
    meta: 'Tax-free',
    taxable: false,
    description: 'Non-taxable round-up or charity contribution.',
    keywords: ['charity', 'ngo', 'round up', 'exempt'],
  },
  {
    id: 'event-corkage-fee',
    title: 'Corkage / event fee',
    badge: 'Fee',
    badgeTone: 'muted',
    category: 'Other',
    meta: 'Taxable',
    taxable: true,
    description: 'Venue, corkage, or custom event surcharge.',
    keywords: ['event', 'venue', 'corkage', 'surcharge'],
  },
];

const TEMPLATES_BY_ID = new Map(CUSTOM_ITEM_TEMPLATES.map((tpl) => [tpl.id, tpl]));

/**
 * Dialog for adding an open-price custom line or ad-hoc fee directly to the
 * POS cart (backed by `is_custom` + `SYS-CUSTOM-ITEM` in Go checkout), paired
 * with a searchable right-hand templates column for rapid one-click fill.
 */
export function CustomItemDialog({
  open,
  currency,
  defaultTaxRate,
  onAdd,
  onClose,
}: {
  readonly open: boolean;
  readonly currency: string;
  readonly defaultTaxRate: number | null;
  readonly onAdd: (line: CartLine) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const priceInputRef = useRef<HTMLInputElement>(null);
  const decimals = currencyDecimals(currency);
  const [name, setName] = useState('');
  const [priceDraft, setPriceDraft] = useState('');
  const [qty, setQty] = useState(1);
  const [taxable, setTaxable] = useState(true);
  const [note, setNote] = useState('');
  const [selectedTemplateId, setSelectedTemplateId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const activeTemplateId = useMemo(() => {
    if (!selectedTemplateId) return null;
    const tpl = TEMPLATES_BY_ID.get(selectedTemplateId);
    if (!tpl) return null;
    return tpl.title === name && tpl.taxable === taxable && (tpl.note ?? '') === note
      ? tpl.id
      : null;
  }, [name, note, selectedTemplateId, taxable]);

  const parsedPrice = parseAmount(priceDraft, decimals);
  const lineTotal = parsedPrice !== null && parsedPrice > 0 ? parsedPrice * qty : 0;

  const applyTemplate = (item: DialogTemplateItem) => {
    const tpl = TEMPLATES_BY_ID.get(item.id);
    if (!tpl) return;
    setSelectedTemplateId(tpl.id);
    setName(tpl.title);
    setTaxable(tpl.taxable);
    setNote(tpl.note ?? '');
    setError(null);
    const input = priceInputRef.current;
    if (input) {
      input.focus();
      if (input.value) input.select();
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const cleanName = name.trim();
    if (!cleanName) {
      setError('Enter a description for the custom item.');
      return;
    }
    if (parsedPrice === null || parsedPrice <= 0) {
      setError('Enter a valid price above zero.');
      return;
    }
    setError(null);
    onAdd(
      customCartLine({
        name: cleanName,
        unitPrice: parsedPrice,
        quantity: qty,
        taxable,
        note: note.trim() || undefined,
      }),
    );
    onClose();
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="small"
      hue="emerald"
      className="md:max-w-[50rem] md:max-h-[min(32.5rem,calc(100dvh-2rem))]"
      sideRailClassName="md:w-[21rem]"
      title="Add custom item"
      subtitle="Open-price item or ad-hoc service fee"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <PlusCircleIcon className="size-4" aria-hidden="true" />
        </span>
      }
      sideRail={
        <DialogTemplateRail
          title="Templates"
          items={CUSTOM_ITEM_TEMPLATES}
          activeId={activeTemplateId}
          onSelect={applyTemplate}
          searchPlaceholder="Search templates…"
          emptyLabel="No matching custom item templates."
          footer={
            <p className={cn(chromeText.xs, 'm-0 flex min-h-9 items-center text-ink3')}>
              Select a template to fill details and jump to price.
            </p>
          }
        />
      }
      footer={
        <>
          <ErpDialogCancel>Cancel</ErpDialogCancel>
          <Btn variant="primary" type="submit" form={formId}>
            {lineTotal > 0 ? `Add · ${formatMoney(lineTotal, currency)}` : 'Add to cart'}
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={submit} noValidate className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}

        <Field dense label="Description" required>
          <TextInput
            autoFocus
            autoComplete="off"
            placeholder="e.g. Same-day courier delivery"
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setError(null);
            }}
          />
        </Field>

        <div className="grid grid-cols-[1fr_auto] gap-2.5">
          <Field dense label="Unit price" required>
            <TextInput
              ref={priceInputRef}
              inputMode="decimal"
              autoComplete="off"
              placeholder={formatMoney(0, currency)}
              value={priceDraft}
              onChange={(e) => {
                setPriceDraft(e.target.value);
                setError(null);
              }}
            />
          </Field>
          <Field dense label="Qty">
            <div className="inline-flex h-9 items-center rounded-[var(--radius)] border border-edge bg-panel">
              <button
                tabIndex={0}
                type="button"
                aria-label="Decrease quantity"
                onClick={() => setQty((q) => Math.max(1, q - 1))}
                className={cn(focusRing, 'grid size-8 place-items-center text-ink2 hover:text-ink')}
              >
                <MinusIcon className="size-3.5" />
              </button>
              <span className={cn(chromeText.sm, 'min-w-7 text-center font-semibold tabular-nums')}>
                {qty}
              </span>
              <button
                tabIndex={0}
                type="button"
                aria-label="Increase quantity"
                onClick={() => setQty((q) => Math.min(999, q + 1))}
                className={cn(focusRing, 'grid size-8 place-items-center text-ink2 hover:text-ink')}
              >
                <PlusIcon className="size-3.5" />
              </button>
            </div>
          </Field>
        </div>

        <div className="flex items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 px-3 py-2">
          <div>
            <p className={cn(chromeText.xs, 'm-0 font-medium text-ink')}>Apply store tax</p>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              {taxable
                ? defaultTaxRate !== null
                  ? `Taxed at ${defaultTaxRate}%`
                  : 'Taxed at store default rate'
                : 'Zero-rated (non-taxable)'}
            </p>
          </div>
          <button
            tabIndex={0}
            type="button"
            role="switch"
            aria-checked={taxable}
            onClick={() => setTaxable((v) => !v)}
            className={cn(
              chromeText.xs,
              focusRing,
              'h-7 rounded-full border px-3 font-semibold transition-colors active:scale-[0.97]',
              taxable
                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                : 'border-edge bg-panel text-ink3',
            )}
          >
            {taxable ? 'Taxable' : 'Tax-free'}
          </button>
        </div>

        <Field dense label="Optional note">
          <TextInput
            autoComplete="off"
            placeholder="Shown on receipt line…"
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>

        <dl
          aria-label="Line preview"
          className={cn(
            chromeText.xs,
            'm-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5 rounded-[var(--radius)] border border-edge bg-panel2/40 px-3 py-2.5',
          )}
        >
          <dt className="text-ink3">Receipt line</dt>
          <dd className="m-0 max-w-[16rem] truncate text-end font-medium text-ink">
            {name.trim() || '—'}
          </dd>
          <dt className="text-ink3">Unit calculation</dt>
          <dd className="m-0 text-end tabular-nums text-ink2">
            {qty} ×{' '}
            {formatMoney(parsedPrice !== null && parsedPrice > 0 ? parsedPrice : 0, currency)}
          </dd>
          <dt className="text-ink3">Tax treatment</dt>
          <dd className="m-0 text-end text-ink2">
            {taxable
              ? defaultTaxRate !== null
                ? `Store tax (${defaultTaxRate}%)`
                : 'Store default tax'
              : 'Tax-free (0%)'}
          </dd>
          <div className="col-span-2 flex items-center justify-between gap-4 border-t border-edge pt-1.5">
            <dt className="font-semibold text-ink">Line amount</dt>
            <dd className="m-0 font-semibold tabular-nums text-ink">
              {formatMoney(lineTotal, currency)}
            </dd>
          </div>
        </dl>
      </form>
    </ErpDialog>
  );
}
