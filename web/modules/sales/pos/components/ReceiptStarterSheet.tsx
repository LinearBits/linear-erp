import { useMemo, useState } from 'react';
import { CheckIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSwitch } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { blankProblem } from '@erp/components/templates/textTemplate';
import { TextTemplateBar } from '@erp/components/templates/TextTemplateBar';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { companyDetails } from '../lib/offlineReceipt';
import { sampleReceiptHtml } from '../lib/receiptSample';
import { RECEIPT_TEMPLATE_STARTERS, type ReceiptDraft } from '../lib/receiptStarters';
import {
  RECEIPT_TEXT_CATEGORIES,
  RECEIPT_TEXT_PARTS,
  RECEIPT_TEXT_VARIABLES,
  RECEIPT_TEXTS,
} from '../lib/receiptTexts';

const PAPERS = [
  { value: '80', label: '80 mm' },
  { value: '58', label: '58 mm' },
  { value: 'A4', label: 'A4' },
] as const;
const SIZES = [
  { value: 'small', label: 'Small' },
  { value: 'medium', label: 'Medium' },
  { value: 'large', label: 'Large' },
] as const;
const SWITCHES = [
  ['show_company_logo', 'Logo'],
  ['show_barcode', 'Barcode'],
  ['show_customer_info', 'Customer'],
  ['show_cashier_name', 'Cashier'],
] as const;

/** Ready-made receipts with a receipt that follows every change, before anything is saved. */
export function ReceiptStarterSheet({
  taken,
  hasDefault,
  onAdded,
  onClose,
}: {
  /** Names in use, so a second copy is not made by accident. */
  readonly taken: readonly string[];
  readonly hasDefault: boolean;
  readonly onAdded: (id: string) => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const { facts, currency } = useTemplateFacts();
  const details = useErpResource(company?.id ? `pos:receipt-company:${company.id}` : null, () =>
    companyDetails(company?.id ?? ''),
  );
  const [first] = RECEIPT_TEMPLATE_STARTERS;
  const [starterId, setStarterId] = useState(first?.id ?? '');
  const [draft, setDraft] = useState<ReceiptDraft>(() => ({
    ...(first?.payload as ReceiptDraft),
    is_default: !hasDefault,
  }));
  const [edited, setEdited] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { guard, prompt } = useUnsavedChanges(edited, { body: 'This receipt is not saved.' });
  const used = useMemo(() => new Set(taken.map((name) => name.trim().toLowerCase())), [taken]);

  const change = (patch: Partial<ReceiptDraft>) => {
    setDraft((now) => ({ ...now, ...patch }));
    setEdited(true);
    setError(null);
  };
  const pick = (id: string) => {
    const next = RECEIPT_TEMPLATE_STARTERS.find((starter) => starter.id === id);
    if (!next || id === starterId) return;
    guard(() => {
      setStarterId(id);
      setDraft((now) => ({ ...next.payload, is_default: now.is_default }));
      setEdited(false);
      setError(null);
    });
  };

  const said = (field: string) => String(details.data?.[field] ?? '').trim() || undefined;
  const html = sampleReceiptHtml(
    draft,
    {
      name: said('legal_name') ?? company?.name ?? 'Your shop',
      address: [said('address'), said('city')].filter(Boolean).join(', ') || undefined,
      phone: said('phone'),
      taxId: said('tax_id'),
      logo: said('logo_url')?.startsWith('http') ? said('logo_url') : undefined,
    },
    (amount) => formatMoney(amount, currency),
  );
  const duplicate = used.has(draft.name.trim().toLowerCase());

  const save = async () => {
    if (busy) return;
    const problem =
      (!draft.name.trim() && 'Give the receipt a name.') ||
      (duplicate && 'You already have a receipt with this name.') ||
      blankProblem(draft.header_text, draft.footer_text, draft.promotional_message);
    if (problem) {
      setError(problem);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const made = await createEntity('ReceiptTemplate', { ...draft, name: draft.name.trim() });
      invalidateErpResources('entity:ReceiptTemplate');
      toast.push(
        draft.is_default ? `${draft.name} added. Checkout prints it now` : `${draft.name} added`,
        'success',
      );
      onAdded(String(made.id ?? ''));
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Could not add the receipt.');
      setBusy(false);
    }
  };

  return (
    <ErpDialog
      open
      size="xlarge"
      hue="emerald"
      padded={false}
      onClose={() => guard(onClose)}
      busy={busy}
      title="Ready-made receipts"
      subtitle="Pick one, change what you like, and watch the receipt."
      footer={
        <>
          <ErpDialogCancel />
          <Btn variant="primary" loading={busy} onClick={() => void save()}>
            Add this receipt
          </Btn>
        </>
      }
    >
      <div className="@container flex flex-col gap-4 p-4">
        <div role="group" aria-label="Ready-made receipts" className="grid gap-1.5 @md:grid-cols-2">
          {RECEIPT_TEMPLATE_STARTERS.map((starter) => {
            const active = starter.id === starterId;
            return (
              <button
                key={starter.id}
                tabIndex={0}
                type="button"
                aria-pressed={active}
                onClick={() => pick(starter.id)}
                className={cn(
                  focusRing,
                  'flex flex-col gap-0.5 rounded-[var(--radius)] border px-3 py-2 text-start',
                  active
                    ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
                    : 'border-edge bg-panel hover:border-edge2',
                )}
              >
                <span
                  className={cn(
                    chromeText.sm,
                    'flex items-center gap-1.5 font-medium',
                    active ? 'text-[var(--eh-ink)]' : 'text-ink',
                  )}
                >
                  {active && <CheckIcon aria-hidden="true" className="size-3.5 shrink-0" />}
                  {starter.label}
                </span>
                <span className={cn(chromeText.xs, 'text-ink3')}>{starter.description}</span>
              </button>
            );
          })}
        </div>
        {error && <ErpFormError>{error}</ErpFormError>}
        <div className="grid items-start gap-4 @2xl:grid-cols-2">
          <div className="flex flex-col gap-3">
            <Field label="Name" hint="Only your team sees this.">
              <TextInput
                value={draft.name}
                maxLength={200}
                autoComplete="off"
                onChange={(event) => change({ name: event.target.value })}
              />
            </Field>
            <Segments
              label="Paper"
              options={PAPERS}
              value={draft.paper_size}
              onChange={(paper_size) => change({ paper_size })}
            />
            <Segments
              label="Text size"
              options={SIZES}
              value={draft.font_size}
              onChange={(font_size) => change({ font_size })}
            />
            <Field label="Top line" hint="Leave it empty to print your company’s name and address.">
              <TextArea
                rows={2}
                value={draft.header_text}
                placeholder={`${company?.name ?? 'Nile Home Store'}\nZamalek branch`}
                onChange={(event) => change({ header_text: event.target.value })}
              />
            </Field>
            <Field label="Last lines">
              <TextArea
                rows={3}
                value={draft.footer_text}
                placeholder="Thank you for your purchase"
                onChange={(event) => change({ footer_text: event.target.value })}
              />
            </Field>
            <Field label="Promotion line">
              <TextInput
                value={draft.promotional_message}
                placeholder="Follow us on Instagram: @nilehomestore"
                onChange={(event) => change({ promotional_message: event.target.value })}
              />
            </Field>
            <TextTemplateBar
              surface="receipt-text"
              label="Lines to add"
              builtIn={RECEIPT_TEXTS}
              parts={RECEIPT_TEXT_PARTS}
              categories={RECEIPT_TEXT_CATEGORIES}
              variables={RECEIPT_TEXT_VARIABLES}
              facts={facts}
              factsLabel="From your company"
              currency={currency}
              current={{
                footer_text: draft.footer_text,
                promotional_message: draft.promotional_message,
              }}
              useLabel="Use this line"
              onUse={(next) =>
                change({
                  footer_text: next['footer_text'] ?? '',
                  promotional_message: next['promotional_message'] ?? '',
                })
              }
            />
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {SWITCHES.map(([key, label]) => (
                <ErpSwitch
                  key={key}
                  label={label}
                  checked={draft[key]}
                  onChange={(on) => change({ [key]: on } as Partial<ReceiptDraft>)}
                />
              ))}
            </div>
            <ErpSwitch
              label="Checkout prints this one"
              checked={draft.is_default}
              onChange={(is_default) => change({ is_default })}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <iframe
              title="Receipt as you change it"
              sandbox=""
              srcDoc={html}
              className="h-[34rem] w-full rounded-[var(--radius)] border border-edge bg-white"
            />
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              A sample sale. After you add it, this page shows the exact print in English and
              Arabic.
            </p>
          </div>
        </div>
      </div>
      {prompt}
    </ErpDialog>
  );
}
