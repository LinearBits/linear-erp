import { useEffect, useRef, useState } from 'react';
import { MailIcon, PrinterIcon, SendIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { readUnlessRefused } from '@erp-platform/api/optionalRead';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Segments } from '@erp/components/Segments';
import { currencyDecimals } from '../lib/checkout';
import { emailSaleReceipt, previewReceipt, printReceipt, type ReceiptHtml } from '../lib/posApi';
import { buildEscPosReceipt, printerManager } from '../lib/hardware/printerManager';
import type { ReceiptLanguage } from '../lib/hardware/receiptTemplate';
import { paymentDetailsOf } from '../lib/salesLedger';
import { receiptTendersFromPayments } from '../lib/tender';
import { errorText } from '../lib/errors';
import type { SaleReceipt } from '../lib/receiptTypes';
import { buildStructuredThermalData } from '../lib/thermalReceipt';

const RECEIPT_LANG_KEY = 'linearbits:pos:receipt-language';

/** This till's last choice, so receipts that print by themselves use it too. */
function defaultReceiptLang(): ReceiptLanguage {
  try {
    const saved = window.localStorage.getItem(RECEIPT_LANG_KEY);
    if (saved === 'en' || saved === 'ar' || saved === 'bilingual') return saved;
  } catch {
    // Blocked storage: the page direction decides.
  }
  if (typeof document !== 'undefined' && document.documentElement.dir === 'rtl') return 'ar';
  return 'en';
}

/**
 * The server's own receipt for a sale (its receipt template, paper width, and
 * language). Supports browser print, direct ESC/POS thermal printing with real
 * structured items/totals/tenders/QR when a hardware printer is connected, and
 * emailing the receipt to a customer.
 */
export function PrintedReceipt(props: {
  readonly saleId: string;
  readonly defaultEmail?: string | undefined;
  readonly receiptData?: SaleReceipt | undefined;
  /** True once for each print the till asked for; the receipt then prints by itself. */
  readonly claimPrint?: (() => boolean) | undefined;
}) {
  return (
    <PanelBoundary what="the printed receipt" resetKeys={[props.saleId]}>
      <PrintedReceiptBody {...props} />
    </PanelBoundary>
  );
}

function PrintedReceiptBody({
  saleId,
  defaultEmail = '',
  receiptData,
  claimPrint,
}: {
  readonly saleId: string;
  readonly defaultEmail?: string | undefined;
  readonly receiptData?: SaleReceipt | undefined;
  readonly claimPrint?: (() => boolean) | undefined;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const fallbackCurrency = useErpCurrency();
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState(420);
  const [lang, setLang] = useState<ReceiptLanguage>(defaultReceiptLang);
  const [issued, setIssued] = useState<ReceiptHtml | null>(null);
  const [printing, setPrinting] = useState(false);
  const [showEmail, setShowEmail] = useState(false);
  const [emailTo, setEmailTo] = useState(defaultEmail);
  const [sendingEmail, setSendingEmail] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pending = useRef(false);
  const serverLang = lang === 'en' ? undefined : lang;
  const preview = useErpResource(issued ? null : `pos:receipt-html:${saleId}:${lang}`, (signal) =>
    previewReceipt(saleId, signal, serverLang),
  );

  const print = async () => {
    setPrinting(true);
    setError(null);
    try {
      const copy = await printReceipt(saleId, serverLang);
      // An original reads the same as its preview: the frame keeps its document
      // and fires no load, so print what it already shows.
      if (frame.current && copy.html === (issued ?? preview.data)?.html) {
        frame.current.contentWindow?.print();
      } else {
        pending.current = true;
      }
      setIssued(copy);
    } catch (err) {
      setError(errorText(err, 'The receipt did not print.'));
    } finally {
      setPrinting(false);
    }
  };

  const printThermal = async () => {
    setPrinting(true);
    setError(null);
    try {
      // Right after checkout the till knows every tender it took; a sale
      // reprinted later reads them from its payments.
      const ownTenders = receiptData?.saleId === saleId ? receiptData.tenders : null;
      // Read before the print is counted: a receipt without its amounts or the
      // tax number is not worth a copy.
      const [saleRecord, companyRecord, payments] = await Promise.all([
        ownTenders ? getEntity('Sale', saleId).catch(() => null) : getEntity('Sale', saleId),
        company?.id ? readUnlessRefused(getEntity('Company', company.id)) : Promise.resolve(null),
        ownTenders
          ? Promise.resolve(null)
          : readUnlessRefused(
              listEntities('Payment', {
                filter: {
                  reference_type: 'sale',
                  reference_id: saleId,
                  payment_type: 'sale_payment',
                },
                fields: ['status', 'amount', 'payment_method', 'created_at'],
                sort: 'created_at',
                size: 50,
              }),
            ),
      ]);
      const copy = await printReceipt(saleId, serverLang);
      setIssued(copy);
      const currency =
        (typeof saleRecord?.['currency'] === 'string' && saleRecord['currency']) ||
        fallbackCurrency ||
        'USD';
      const strField = (k: string): string | undefined =>
        typeof companyRecord?.[k] === 'string' && companyRecord[k].trim()
          ? companyRecord[k].trim()
          : undefined;
      const data = buildStructuredThermalData({
        saleId,
        saleRecord,
        receiptData,
        tenders:
          ownTenders ??
          receiptTendersFromPayments(
            payments?.items ?? [],
            Number(saleRecord?.['change_given']) || 0,
            paymentDetailsOf(saleRecord),
          ),
        storeName: strField('name') || company?.name || 'LinearBits POS',
        taxId: strField('tax_id'),
        address: strField('address'),
        phone: strField('phone'),
        zone: company?.timezone,
      });
      const buf = buildEscPosReceipt(data, {
        width: printerManager.paperColumns(),
        cut: true,
        currency,
        decimals: currencyDecimals(currency),
        language: lang,
      });
      await printerManager.sendRaw(buf);
      toast.push('Receipt sent to ESC/POS thermal printer', 'success');
    } catch (err) {
      setError(errorText(err, 'Thermal print failed.'));
    } finally {
      setPrinting(false);
    }
  };

  const sendEmail = async () => {
    if (!emailTo.trim()) return;
    setSendingEmail(true);
    setError(null);
    try {
      await emailSaleReceipt({
        saleId,
        to: emailTo.trim(),
        ...(lang !== 'en' ? { language: lang } : {}),
      });
      toast.push(`Receipt emailed to ${emailTo.trim()}`, 'success');
      setShowEmail(false);
    } catch (err) {
      setError(errorText(err, 'Could not email the receipt.'));
    } finally {
      setSendingEmail(false);
    }
  };

  const printNow = useRef<() => void>(() => undefined);
  useEffect(() => {
    printNow.current = () => void (printerManager.isConnected() ? printThermal() : print());
  });
  useEffect(() => {
    if (claimPrint?.()) printNow.current();
  }, [claimPrint]);

  const shown = issued ?? preview.data ?? null;
  const thermalConnected = printerManager.isConnected();

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <p className={cn(chromeText.xs, 'min-w-32 flex-1 text-ink3')}>
          {issued
            ? issued.kind === 'copy'
              ? `Printed copy ${issued.copyNumber || ''}`.trim()
              : 'Printed original'
            : 'Preview: nothing is issued until you print.'}
        </p>
        <Segments<ReceiptLanguage>
          label="Receipt language"
          value={lang}
          onChange={(next) => {
            setIssued(null);
            setLang(next);
            try {
              window.localStorage.setItem(RECEIPT_LANG_KEY, next);
            } catch {
              // Blocked storage: the choice lasts for this receipt only.
            }
          }}
          options={[
            { value: 'en', label: 'EN' },
            { value: 'ar', label: 'AR' },
            { value: 'bilingual', label: 'EN/AR' },
          ]}
        />
        <Btn
          size="xs"
          variant="quiet"
          icon={<MailIcon className="size-3" />}
          aria-expanded={showEmail}
          onClick={() => setShowEmail((v) => !v)}
        >
          Email
        </Btn>
        {thermalConnected && (
          <Btn
            size="xs"
            variant="ghost"
            icon={<PrinterIcon className="size-3" />}
            loading={printing}
            onClick={() => void printThermal()}
          >
            Thermal print
          </Btn>
        )}
        <Btn
          size="xs"
          variant="ghost"
          icon={<PrinterIcon className="size-3" />}
          loading={printing}
          onClick={() => void print()}
        >
          {printing ? 'Printing…' : issued ? 'Print a copy' : 'Print'}
        </Btn>
      </div>
      {showEmail && (
        <form
          data-print="hide"
          className="flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-2"
          onSubmit={(e) => {
            e.preventDefault();
            void sendEmail();
          }}
        >
          <TextInput
            type="email"
            required
            autoComplete="off"
            placeholder="customer@example.com"
            aria-label="Customer email address"
            value={emailTo}
            onChange={(e) => setEmailTo(e.target.value)}
            className="flex-1"
          />
          <Btn
            size="xs"
            variant="primary"
            type="submit"
            icon={<SendIcon className="size-3" />}
            loading={sendingEmail}
            disabled={!emailTo.trim()}
          >
            {sendingEmail ? 'Sending…' : 'Send'}
          </Btn>
        </form>
      )}
      {error && <ErpFormError>{error}</ErpFormError>}
      {preview.error && !shown ? (
        <LoadFailed what="the receipt" error={preview.error} onRetry={preview.reload} />
      ) : !shown ? (
        <Skeleton className="h-80 w-full" ariaLabel="Loading the receipt" />
      ) : (
        <iframe
          ref={frame}
          title="Printed receipt"
          sandbox="allow-same-origin allow-modals"
          srcDoc={shown.html}
          onLoad={() => {
            const doc = frame.current?.contentDocument;
            if (doc) setHeight(Math.min(1600, Math.max(240, doc.documentElement.scrollHeight + 8)));
            if (pending.current) {
              pending.current = false;
              frame.current?.contentWindow?.print();
            }
          }}
          style={{ height }}
          className="w-full rounded-[var(--radius)] border border-edge bg-panel"
        />
      )}
    </div>
  );
}
