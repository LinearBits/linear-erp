import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import {
  CircleCheckIcon,
  FileScanIcon,
  PlusIcon,
  SquareIcon,
  Trash2Icon,
  TriangleAlertIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, TextArea, TextInput } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { FieldInput } from '@erp/components/EntityForm';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { ErpStack } from '@erp/components/PageKit';
import {
  BILL_DATE,
  BILL_FILE_ACCEPT,
  billPayload,
  draftOf,
  draftProblems,
  DUE_DATE,
  EMPTY_LINE,
  emptyDraft,
  fileProblem,
  findDuplicate,
  findSuppliers,
  PRICES_INCLUDE_TAX,
  readBill,
  readingError,
  saveBill,
  SUPPLIER,
  sureSupplier,
  totalGap,
  type BillDraft,
  type BillReading,
  type DraftLine,
  type ExistingBill,
  type PricesIncludeTax,
  type SavedBill,
  type SupplierMatch,
} from '../lib/billReader';
import { financePath, recordPath } from '../lib/links';

interface Read {
  readonly reading: BillReading;
  readonly documentUrl: string;
  readonly fileName: string;
}

function Checks({ reading }: { readonly reading: BillReading }) {
  const failed = reading.checks.filter((check) => !check.ok);
  const passed = reading.checks.filter((check) => check.ok);
  return (
    <ul aria-label="Checks on the reading" className="m-0 flex list-none flex-col gap-1.5 p-0">
      {failed.map((check) => (
        <li key={check.code} className={cn(chromeText.sm, 'flex items-start gap-1.5 text-warn')}>
          <TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
          <span>{check.message}</span>
        </li>
      ))}
      {passed.map((check) => (
        <li key={check.code} className={cn(chromeText.sm, 'flex items-start gap-1.5 text-ink3')}>
          <CircleCheckIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
          <span>{check.message}</span>
        </li>
      ))}
    </ul>
  );
}

function Printed({
  reading,
  money,
}: {
  readonly reading: BillReading;
  readonly money: (value: number) => string;
}) {
  const bill = reading.bill;
  const figures: readonly (readonly [string, number | null])[] = [
    ['Subtotal', bill.subtotal],
    ['Discount', bill.discount],
    ['Tax', bill.tax],
    ['Other charges', bill.other_charges],
    ['Total', bill.total],
  ];
  return (
    <dl aria-label="As printed on the document" className="m-0 flex flex-wrap gap-x-6 gap-y-1">
      <div className="flex gap-1.5">
        <dt className={cn(chromeText.sm, 'text-ink3')}>Supplier</dt>
        <dd className={cn(chromeText.sm, 'm-0 text-ink')}>
          {bill.supplier_name || 'Not found'}
          {bill.supplier_tax_id ? ` (tax no. ${bill.supplier_tax_id})` : ''}
        </dd>
      </div>
      {figures.flatMap(([label, value]) =>
        value === null
          ? []
          : [
              <div key={label} className="flex gap-1.5">
                <dt className={cn(chromeText.sm, 'text-ink3')}>{label}</dt>
                <dd className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>{money(value)}</dd>
              </div>,
            ],
      )}
    </dl>
  );
}

/**
 * A supplier's bill read off a PDF or a picture (`POST /api/v1/ai/bill`), or
 * entered by hand from an empty form. A document is stored in the workspace,
 * Claude reports what it says, and the server checks that the figures add up.
 * The person corrects the form here and saves it as a draft bill, which the
 * ERP prices from its lines with the company's tax rules; nothing is posted
 * until the bill is issued.
 */
export default function ReadBillPage() {
  const companyCurrency = useErpCurrency();
  const [file, setFile] = useState<File | null>(null);
  const [read, setRead] = useState<Read | null>(null);
  const [draft, setDraft] = useState<BillDraft | null>(null);
  const [suppliers, setSuppliers] = useState<readonly SupplierMatch[]>([]);
  const [busy, setBusy] = useState<'reading' | 'saving' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [problems, setProblems] = useState<readonly string[]>([]);
  const [duplicate, setDuplicate] = useState<ExistingBill | null>(null);
  const [saved, setSaved] = useState<SavedBill | null>(null);
  const inFlight = useRef<AbortController | null>(null);
  const picker = useRef<HTMLInputElement>(null);

  useEffect(() => () => inFlight.current?.abort(), []);

  const bill = read?.reading.bill;
  // Once there is a form, an empty currency means the company's own: that
  // is what the bill is saved in.
  const currency = draft
    ? draft.currency.trim().toUpperCase() || companyCurrency
    : bill?.currency || companyCurrency;
  const money = (value: number) => formatMoney(value, currency);
  const problem = file ? fileProblem(file) : null;

  const startOver = () => {
    inFlight.current?.abort();
    setFile(null);
    setRead(null);
    setDraft(null);
    setSuppliers([]);
    setBusy(null);
    setError(null);
    setProblems([]);
    setDuplicate(null);
    setSaved(null);
    if (picker.current) picker.current.value = '';
  };

  const byHand = () => {
    setDraft(emptyDraft(localIsoDay()));
    setError(null);
  };

  const onPick = (event: ChangeEvent<HTMLInputElement>) => {
    setFile(event.target.files?.[0] ?? null);
    setError(null);
  };

  const readIt = async () => {
    if (!file || problem || busy) return;
    const controller = new AbortController();
    inFlight.current = controller;
    setBusy('reading');
    setError(null);
    try {
      const result = await readBill(file, controller.signal);
      const reading = result.reading;
      const next = draftOf(reading.bill);
      let candidates: readonly SupplierMatch[] = [];
      if (reading.bill.is_bill && reading.bill.supplier_name) {
        // The bill can be entered without the lookup: the supplier is then chosen by hand.
        candidates = await findSuppliers(reading.bill.supplier_name, controller.signal).catch(
          () => [],
        );
      }
      if (controller.signal.aborted) return;
      setRead({ reading, documentUrl: result.file.url, fileName: file.name });
      setSuppliers(candidates);
      setDraft({ ...next, supplierId: sureSupplier(candidates, reading.bill.supplier_name) });
    } catch (failure) {
      if (!controller.signal.aborted) setError(readingError(failure));
    } finally {
      if (inFlight.current === controller) {
        inFlight.current = null;
        setBusy(null);
      }
    }
  };

  const change = (patch: Partial<BillDraft>) => {
    setDraft((current) => (current ? { ...current, ...patch } : current));
    setProblems([]);
    setDuplicate(null);
  };
  const changeLine = (index: number, patch: Partial<DraftLine>) => {
    if (!draft) return;
    change({ lines: draft.lines.map((line, i) => (i === index ? { ...line, ...patch } : line)) });
  };

  const save = async (evenIfDuplicate: boolean) => {
    if (!draft || busy) return;
    const found = draftProblems(draft);
    setProblems(found);
    if (found.length > 0) return;
    setBusy('saving');
    setError(null);
    try {
      if (!evenIfDuplicate) {
        const existing = await findDuplicate(draft.supplierId, draft.reference);
        if (existing) {
          setDuplicate(existing);
          return;
        }
      }
      setSaved(await saveBill(billPayload(draft, companyCurrency), read?.documentUrl));
    } catch (failure) {
      setError(readingError(failure));
    } finally {
      setBusy(null);
    }
  };

  const gap = saved && bill ? totalGap(saved.total, bill.total) : null;

  return (
    <ErpPage
      icon={FileScanIcon}
      eyebrow="Finance"
      title="Enter a supplier bill"
      description="Upload a bill to have it read, or enter it by hand. Check it, then save it as a draft."
      actions={
        <ButtonLink size="sm" variant="quiet" to={financePath('bills')}>
          Supplier bills
        </ButtonLink>
      }
    >
      <ErpStack>
        {!read && !draft && (
          <ErpPanel title="The document" collapsible={false}>
            <div className="flex flex-col gap-3">
              <Field
                label="Bill (PDF or picture)"
                hint="A PDF up to 10 MB, or a PNG, JPEG, WebP or GIF up to 5 MB."
              >
                <input
                  ref={picker}
                  type="file"
                  accept={BILL_FILE_ACCEPT}
                  aria-label="Bill (PDF or picture)"
                  disabled={busy !== null}
                  onChange={onPick}
                />
              </Field>
              {problem && (
                <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
                  {problem}
                </p>
              )}
              <div className="flex flex-wrap items-center gap-2">
                <Btn
                  variant="primary"
                  icon={<FileScanIcon />}
                  disabled={!file || problem !== null || busy !== null}
                  onClick={() => void readIt()}
                >
                  Read the bill
                </Btn>
                {busy === 'reading' && (
                  <>
                    <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
                      Reading {file?.name}…
                    </p>
                    <Btn icon={<SquareIcon />} onClick={() => inFlight.current?.abort()}>
                      Stop
                    </Btn>
                  </>
                )}
              </div>
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                The document is stored in this workspace and read by Claude. Nothing becomes a bill
                until you save it.
              </p>
              <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-3">
                <span className={cn(chromeText.sm, 'text-ink3')}>No file to read?</span>
                <Btn disabled={busy !== null} onClick={byHand}>
                  Enter it by hand
                </Btn>
              </div>
            </div>
          </ErpPanel>
        )}
        {error && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
            {error}
          </p>
        )}
        {read && bill && !bill.is_bill && (
          <ErpPanel title="Not a supplier bill" collapsible={false}>
            <div className="flex flex-col gap-3">
              <Checks reading={read.reading} />
              <div className="flex flex-wrap gap-2">
                <Btn onClick={startOver}>Read another document</Btn>
              </div>
            </div>
          </ErpPanel>
        )}
        {draft && !saved && (!read || bill?.is_bill) && (
          <>
            {read && (
              <ErpPanel title={`Read from ${read.fileName}`} collapsible={false}>
                <div className="flex flex-col gap-3">
                  <Printed reading={read.reading} money={money} />
                  <Checks reading={read.reading} />
                </div>
              </ErpPanel>
            )}
            <ErpPanel title="The bill to save" collapsible={false}>
              <div className="flex flex-col gap-3">
                <div className="grid gap-3 sm:grid-cols-2">
                  <Field
                    label="Supplier *"
                    {...(draft.supplierId
                      ? {}
                      : {
                          hint: bill?.supplier_name
                            ? `No supplier is named exactly “${bill.supplier_name}”. Choose the one this bill is from.`
                            : 'Choose the supplier this bill is from.',
                        })}
                  >
                    <FieldInput
                      field={SUPPLIER}
                      value={draft.supplierId}
                      onChange={(value) => change({ supplierId: String(value) })}
                    />
                  </Field>
                  <Field label="Supplier’s reference">
                    <TextInput
                      aria-label="Supplier’s reference"
                      value={draft.reference}
                      onChange={(event) => change({ reference: event.target.value })}
                    />
                  </Field>
                  <Field label="Bill date *">
                    <FieldInput
                      field={BILL_DATE}
                      value={draft.billDate}
                      onChange={(value) => change({ billDate: String(value) })}
                    />
                  </Field>
                  <Field label="Due date">
                    <FieldInput
                      field={DUE_DATE}
                      value={draft.dueDate}
                      onChange={(value) => change({ dueDate: String(value) })}
                    />
                  </Field>
                  <Field
                    label="Currency"
                    hint={`Leave empty for the company currency${companyCurrency ? ` (${companyCurrency})` : ''}.`}
                  >
                    <TextInput
                      aria-label="Currency"
                      value={draft.currency}
                      onChange={(event) => change({ currency: event.target.value })}
                    />
                  </Field>
                  <Field label="Prices include tax">
                    <FieldInput
                      field={PRICES_INCLUDE_TAX}
                      value={draft.pricesIncludeTax}
                      onChange={(value) => change({ pricesIncludeTax: value as PricesIncludeTax })}
                    />
                  </Field>
                </div>
                {!draft.supplierId && suppliers.length > 0 && (
                  <div className="flex flex-wrap items-center gap-2">
                    <span className={cn(chromeText.sm, 'text-ink3')}>
                      Suppliers with a like name:
                    </span>
                    {suppliers.map((supplier) => (
                      <Btn key={supplier.id} onClick={() => change({ supplierId: supplier.id })}>
                        {supplier.name}
                      </Btn>
                    ))}
                  </div>
                )}
                <table aria-label="Lines" className="w-full border-separate border-spacing-y-1">
                  <thead>
                    <tr className={cn(chromeText.xs, 'text-start text-ink3')}>
                      <th scope="col" className="font-medium">
                        Description
                      </th>
                      <th scope="col" className="w-24 font-medium">
                        Quantity
                      </th>
                      <th scope="col" className="w-32 font-medium">
                        Unit price
                      </th>
                      <th scope="col" className="w-28 font-medium">
                        Discount
                      </th>
                      <th scope="col" className="w-28 font-medium">
                        Landed cost (freight, duty…)
                      </th>
                      <th scope="col" className="w-10">
                        <span className="sr-only">Remove</span>
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {draft.lines.map((line, index) => (
                      <tr key={index}>
                        <td className="pe-2">
                          <TextInput
                            aria-label={`Line ${index + 1} description`}
                            value={line.description}
                            onChange={(event) =>
                              changeLine(index, { description: event.target.value })
                            }
                          />
                        </td>
                        <td className="pe-2">
                          <TextInput
                            aria-label={`Line ${index + 1} quantity`}
                            inputMode="decimal"
                            value={line.quantity}
                            onChange={(event) =>
                              changeLine(index, { quantity: event.target.value })
                            }
                          />
                        </td>
                        <td className="pe-2">
                          <TextInput
                            aria-label={`Line ${index + 1} unit price`}
                            inputMode="decimal"
                            value={line.unitPrice}
                            onChange={(event) =>
                              changeLine(index, { unitPrice: event.target.value })
                            }
                          />
                        </td>
                        <td className="pe-2">
                          <TextInput
                            aria-label={`Line ${index + 1} discount`}
                            inputMode="decimal"
                            value={line.discount}
                            onChange={(event) =>
                              changeLine(index, { discount: event.target.value })
                            }
                          />
                        </td>
                        <td className="pe-2 text-center">
                          <input
                            type="checkbox"
                            aria-label={`Line ${index + 1} is a landed cost`}
                            className="size-4 accent-[var(--accent)]"
                            checked={line.landedCost}
                            onChange={(event) =>
                              changeLine(index, { landedCost: event.target.checked })
                            }
                          />
                        </td>
                        <td>
                          <Btn
                            aria-label={`Remove line ${index + 1}`}
                            icon={<Trash2Icon />}
                            onClick={() =>
                              change({ lines: draft.lines.filter((_, i) => i !== index) })
                            }
                          />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  A landed-cost line clears freight or duty already added to stock costs, instead of
                  counting it as an expense.
                </p>
                <div>
                  <Btn
                    icon={<PlusIcon />}
                    onClick={() => change({ lines: [...draft.lines, EMPTY_LINE] })}
                  >
                    Add a line
                  </Btn>
                </div>
                <Field label="Notes">
                  <TextArea
                    aria-label="Notes"
                    rows={2}
                    value={draft.notes}
                    onChange={(event) => change({ notes: event.target.value })}
                  />
                </Field>
                {problems.length > 0 && (
                  <ul role="alert" className={cn(chromeText.sm, 'm-0 list-none p-0 text-bad')}>
                    {problems.map((item) => (
                      <li key={item}>{item}</li>
                    ))}
                  </ul>
                )}
                {duplicate && (
                  <div role="alert" className="flex flex-wrap items-center gap-2">
                    <p className={cn(chromeText.sm, 'm-0 text-warn')}>
                      A bill from this supplier with the same reference is already entered
                      {duplicate.number
                        ? ` (${duplicate.number}${duplicate.status ? `, ${duplicate.status}` : ''})`
                        : duplicate.status === 'draft' || !duplicate.status
                          ? ' (a draft)'
                          : ` (${duplicate.status})`}
                      .
                    </p>
                    <ButtonLink
                      size="sm"
                      variant="quiet"
                      to={recordPath('finance', 'bills', duplicate.id)}
                    >
                      Open it
                    </ButtonLink>
                    <Btn disabled={busy !== null} onClick={() => void save(true)}>
                      Save this one too
                    </Btn>
                  </div>
                )}
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                    Saved as a draft. The ERP works out tax and the total from the lines; nothing is
                    posted until you issue the bill.
                  </p>
                  <div className="flex flex-wrap gap-2">
                    <Btn disabled={busy === 'saving'} onClick={startOver}>
                      Start over
                    </Btn>
                    <Btn
                      variant="primary"
                      disabled={busy !== null}
                      onClick={() => void save(false)}
                    >
                      {busy === 'saving' ? 'Saving…' : 'Save as draft bill'}
                    </Btn>
                  </div>
                </div>
              </div>
            </ErpPanel>
          </>
        )}
        {saved && (
          <ErpPanel title="Draft bill saved" collapsible={false}>
            <div className="flex flex-col gap-3">
              <p className="m-0 text-ink">
                The ERP priced it at {money(saved.total)}: {money(saved.subtotal)} before tax and{' '}
                {money(saved.tax)} tax.
              </p>
              {gap !== null && bill && bill.total !== null && (
                <p className={cn(chromeText.sm, 'm-0 text-warn')}>
                  The document says {money(bill.total)}, which is {money(Math.abs(gap))}{' '}
                  {gap > 0 ? 'less' : 'more'} than the ERP’s total: the ERP applies the company’s
                  own tax rules to the lines. If the draft is wrong, cancel it under Supplier bills
                  and read the bill again with the lines corrected.
                </p>
              )}
              {gap === null && bill && bill.total !== null && (
                <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
                  <Chip tone="good" icon={null}>
                    Matches
                  </Chip>{' '}
                  The ERP’s total is the total on the document.
                </p>
              )}
              {read && (
                <p className={cn(chromeText.sm, 'm-0', saved.attached ? 'text-ink3' : 'text-warn')}>
                  {saved.attached
                    ? 'The document is attached to the bill.'
                    : 'The document could not be attached to the bill. It is stored in this workspace, but the bill does not link to it.'}
                </p>
              )}
              <div className="flex flex-wrap gap-2">
                <ButtonLink variant="primary" to={recordPath('finance', 'bills', saved.id)}>
                  Open the bill
                </ButtonLink>
                <Btn onClick={startOver}>{read ? 'Read another bill' : 'Enter another bill'}</Btn>
              </div>
            </div>
          </ErpPanel>
        )}
      </ErpStack>
    </ErpPage>
  );
}
