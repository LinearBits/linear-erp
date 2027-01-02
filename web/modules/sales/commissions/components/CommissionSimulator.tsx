import { useId, useState, type FormEvent } from 'react';
import { CalculatorIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { Sheet } from '@erp/components/Sheet';
import { Segments } from '@erp/components/Segments';
import { previewBasis, type CommissionPreview, type SimulatedChannel } from '../lib/preview';

const CHANNELS: readonly { value: SimulatedChannel; label: string }[] = [
  { value: 'pos', label: 'Till sale' },
  { value: 'invoice', label: 'Invoice' },
];

/**
 * "Simulate": previews the commission rule and amount `calculateCommission`
 * would give an employee for a till sale or an invoice, without booking anything.
 */
export function CommissionSimulator({ money }: { readonly money: (value: number) => string }) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [employeeId, setEmployeeId] = useState('');
  const [saleTotal, setSaleTotal] = useState('1000');
  const [channel, setChannel] = useState<SimulatedChannel>('pos');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<{
    readonly asked: string;
    readonly preview: CommissionPreview;
  } | null>(null);
  const formId = useId();
  const parsedTotal = Number(saleTotal);
  const ready = Boolean(employeeId) && Number.isFinite(parsedTotal) && parsedTotal > 0;
  // A preview stands only for the inputs it was asked with.
  const asked = [employeeId, saleTotal, channel].join('\n');
  const shown = result?.asked === asked ? result.preview : null;

  const preview = async (event: FormEvent) => {
    event.preventDefault();
    if (!ready || busy) return;
    setBusy(true);
    try {
      setResult({
        asked,
        preview: await callErpFunction<CommissionPreview>('calculateCommission', {
          employee_id: employeeId,
          sale_total: Number(saleTotal),
          sales_channel: channel,
        }),
      });
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Commission preview failed.', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Btn
        size="sm"
        variant="quiet"
        icon={<CalculatorIcon className="size-3.5" />}
        onClick={() => {
          setResult(null);
          setOpen(true);
        }}
      >
        Simulate
      </Btn>
      <Sheet
        open={open}
        size="lg"
        onClose={() => {
          if (!busy) setOpen(false);
        }}
        title="Commission simulator"
        subtitle="Preview the commission rule and payout for a sale or an invoice."
        footer={
          <>
            <Btn variant="ghost" onClick={() => setOpen(false)} disabled={busy}>
              Close
            </Btn>
            <Btn
              type="submit"
              form={formId}
              variant="primary"
              loading={busy}
              disabled={!ready || busy}
            >
              {busy ? 'Calculating…' : 'Preview payout'}
            </Btn>
          </>
        }
      >
        <ErpStack as="form" id={formId} onSubmit={(event) => void preview(event)}>
          <Segments<SimulatedChannel>
            label="What was sold through"
            options={CHANNELS}
            value={channel}
            disabled={busy}
            onChange={setChannel}
          />
          <div inert={busy || undefined}>
            <Field label="Employee" required>
              <RefPicker
                entity="Employee"
                name="comm_emp"
                label="Employee"
                value={employeeId}
                onChange={(id) => {
                  if (!busy) setEmployeeId(id);
                }}
              />
            </Field>
          </div>
          <Field
            label={channel === 'invoice' ? 'Invoice total before tax' : 'Pre-tax sale total'}
            required
          >
            <TextInput
              type="number"
              inputMode="decimal"
              min="0"
              step="any"
              value={saleTotal}
              disabled={busy}
              onChange={(e) => setSaleTotal(e.target.value)}
            />
          </Field>
          <div aria-live="polite" aria-busy={busy}>
            {shown && (
              <div className="rounded-[var(--radius)] border border-edge bg-panel2 p-3">
                <span className={cn(chromeText.xs, 'block text-ink3')}>Estimated commission</span>
                <p className="mt-1 text-2xl font-bold text-ink tabular-nums">
                  {money(Number(shown.commission_amount ?? 0))}
                </p>
                <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
                  {previewBasis(shown, money, channel)}
                </p>
              </div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-2 text-xs">
            <LogicFlowButton
              target={{ kind: 'rule', id: 'commissions.calculate', title: 'Commission rule' }}
            >
              Commission rule flow
            </LogicFlowButton>
            <LogicFlowButton
              target={{
                kind: 'rule',
                id: 'commissions.clawback_policy',
                title: 'Clawback policy',
              }}
            >
              Clawback flow
            </LogicFlowButton>
            <ButtonLink size="xs" variant="quiet" to={ruleStudioPath('commissions.calculate')}>
              Edit commission rule
            </ButtonLink>
            <ButtonLink
              size="xs"
              variant="quiet"
              to={ruleStudioPath('commissions.clawback_policy')}
            >
              Edit clawback policy
            </ButtonLink>
          </div>
        </ErpStack>
      </Sheet>
    </>
  );
}
