import { useState } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useEdited } from '@erp/hooks/useEdited';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Segments } from '@erp/components/Segments';
import { cartLineSignatureKey, type CartLine, type CartModifier } from '../lib/cart';
import { parseAmount } from '../lib/checkout';
import { listModifierCatalog, type KitchenCourse } from '../lib/posHospitalityApi';

const COURSES: readonly { value: KitchenCourse; label: string }[] = [
  { value: 'drinks', label: 'Drinks' },
  { value: 'starter', label: 'Starter' },
  { value: 'main', label: 'Main' },
  { value: 'dessert', label: 'Dessert' },
  { value: 'other', label: 'Other' },
];

/** Configures kitchen coursing, seat assignment, modifiers, open price, and prep notes on a line. */
export function ModifierSheet({
  line,
  unitPrice,
  currency,
  decimals,
  onSave,
  onClose,
}: {
  readonly line: CartLine;
  readonly unitPrice: number | undefined;
  readonly currency: string;
  readonly decimals: number;
  readonly onSave: (next: CartLine) => void;
  readonly onClose: () => void;
}) {
  const money = (n: number) => formatMoney(n, currency || undefined);
  const catalog = useErpResource('pos:modifiers', (signal) => listModifierCatalog(signal));
  const [course, setCourse] = useState<KitchenCourse>(line.course ?? 'main');
  const [seat, setSeat] = useState(String(line.seatNumber ?? 1));
  const [kitchenNotes, setKitchenNotes] = useState(line.kitchenNotes ?? '');
  const [pickedIds, setPickedIds] = useState<readonly string[]>(() =>
    (line.modifiers ?? []).map((m) => m.id),
  );
  const [openPriceText, setOpenPriceText] = useState(
    line.openPrice !== undefined ? String(line.openPrice) : '',
  );
  const dirty = useEdited(course, seat, kitchenNotes, pickedIds, openPriceText);
  const [error, setError] = useState<string | null>(null);

  const groups = (catalog.data?.groups ?? []).filter((g) => {
    if (g.product_ids.length === 0 && g.category_ids.length === 0) return true;
    if (g.product_ids.includes(line.productId)) return true;
    return !!line.categoryId && g.category_ids.includes(line.categoryId);
  });
  const options = catalog.data?.options ?? [];

  const toggleOption = (optionId: string, groupId: string, single: boolean) => {
    setError(null);
    setPickedIds((cur) => {
      if (single) {
        const siblings = new Set(options.filter((o) => o.group_id === groupId).map((o) => o.id));
        const filtered = cur.filter((id) => !siblings.has(id));
        return cur.includes(optionId) ? filtered : [...filtered, optionId];
      }
      return cur.includes(optionId) ? cur.filter((id) => id !== optionId) : [...cur, optionId];
    });
  };

  const apply = () => {
    for (const grp of groups) {
      const grpOptionIds = new Set(options.filter((o) => o.group_id === grp.id).map((o) => o.id));
      if (grpOptionIds.size === 0) continue;
      const count = pickedIds.filter((id) => grpOptionIds.has(id)).length;
      const minReq = Math.max(grp.min_select, grp.required ? 1 : 0);
      if (count < minReq) {
        setError(`"${grp.name}" requires at least ${minReq} selection${minReq === 1 ? '' : 's'}.`);
        return;
      }
      const maxAllowed =
        grp.selection_mode === 'single' ? 1 : (grp.max_select ?? 0);
      if (maxAllowed > 0 && count > maxAllowed) {
        setError(
          `"${grp.name}" allows at most ${maxAllowed} selection${maxAllowed === 1 ? '' : 's'}.`,
        );
        return;
      }
    }
    // A modifier already on the line stays when the catalog did not load or no longer lists it.
    const listed = new Set(options.map((o) => o.id));
    const selectedMods: CartModifier[] = [
      ...options
        .filter((o) => pickedIds.includes(o.id))
        .map((o) => ({ id: o.id, name: o.name, priceDelta: o.price_delta })),
      ...(line.modifiers ?? []).filter((m) => pickedIds.includes(m.id) && !listed.has(m.id)),
    ];
    const parsedOpen = openPriceText.trim() ? parseAmount(openPriceText, decimals) : null;
    if (openPriceText.trim() && (parsedOpen === null || parsedOpen <= 0)) {
      setError('Enter an open price above zero, or leave it empty.');
      return;
    }
    const seatNum = Number(seat.trim());
    if (!Number.isInteger(seatNum) || seatNum < 1) {
      setError('Enter a seat number of 1 or more.');
      return;
    }
    const nextSeat = seatNum;
    const nextNotes = kitchenNotes.trim() || undefined;
    const nextMods = selectedMods.length > 0 ? selectedMods : undefined;
    const nextOpen = parsedOpen !== null && parsedOpen > 0 ? parsedOpen : undefined;
    const nextKey = cartLineSignatureKey({
      productId: line.productId,
      variantId: line.variantId,
      modifiers: nextMods,
      course,
      seatNumber: nextSeat,
      kitchenNotes: nextNotes,
      openPrice: nextOpen,
    });
    onSave({
      ...line,
      key: nextKey,
      course,
      seatNumber: nextSeat,
      kitchenNotes: nextNotes,
      modifiers: nextMods,
      openPrice: nextOpen,
    });
    onClose();
  };

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      dirty={dirty}
      title={`${line.name} · Kitchen & modifiers`}
      subtitle="Set course, seat, prep notes, and modifier add-ons."
      footer={
        <>
          <ErpDialogCancel />
          <Btn variant="primary" disabled={!catalog.data && !catalog.error} onClick={apply}>
            Apply
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <Segments<KitchenCourse>
          label="Course"
          value={course}
          onChange={setCourse}
          options={COURSES}
        />
        <div className="grid grid-cols-2 gap-2">
          <Field label="Seat #">
            <TextInput inputMode="numeric" value={seat} onChange={(e) => setSeat(e.target.value)} />
          </Field>
          {(unitPrice === 0 || line.openPrice !== undefined) && (
            <Field label="Open price">
              <TextInput
                inputMode="decimal"
                value={openPriceText}
                placeholder="0.00"
                onChange={(e) => setOpenPriceText(e.target.value)}
              />
            </Field>
          )}
        </div>
        <Field label="Kitchen notes" hint="Allergies, temperature, substitutions…">
          <TextInput
            value={kitchenNotes}
            placeholder="e.g. No onions, sauce on the side"
            onChange={(e) => setKitchenNotes(e.target.value)}
          />
        </Field>
        {catalog.loading && !catalog.data && (
          <Skeleton className="h-16 w-full" ariaLabel="Loading modifiers" />
        )}
        {catalog.error && !catalog.data && (
          <LoadFailed what="the modifiers" error={catalog.error} onRetry={catalog.reload} />
        )}
        {groups.map((grp) => {
          const opts = options.filter((o) => o.group_id === grp.id);
          if (opts.length === 0) return null;
          return (
            <div key={grp.id} className="flex flex-col gap-1.5 border-t border-edge pt-2.5">
              <p className={cn(chromeText.xs, 'font-semibold text-ink2')}>
                {grp.name} {grp.required ? '· Required' : ''}
              </p>
              <div className="flex flex-wrap gap-1.5">
                {opts.map((opt) => {
                  const active = pickedIds.includes(opt.id);
                  return (
                    <Btn
                      key={opt.id}
                      size="xs"
                      variant={active ? 'primary' : 'quiet'}
                      aria-pressed={active}
                      onClick={() => toggleOption(opt.id, grp.id, grp.selection_mode === 'single')}
                    >
                      {opt.name}
                      {opt.price_delta > 0
                        ? ` (+${money(opt.price_delta)})`
                        : opt.price_delta < 0
                          ? ` (−${money(-opt.price_delta)})`
                          : ''}
                    </Btn>
                  );
                })}
              </div>
            </div>
          );
        })}
        {error && <ErpFormError>{error}</ErpFormError>}
      </div>
    </ErpDialog>
  );
}
