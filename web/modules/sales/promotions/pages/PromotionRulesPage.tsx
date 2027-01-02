import { useEffect, useRef, useState, type FormEvent, type MouseEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { BadgePercentIcon, PencilIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityAction } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { getEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useFocusRescue } from '@erp/components/focusRescue';
import {
  ErpSection,
  ErpStack,
  ErpToolbar,
  SplitView,
  useExpandSection,
} from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { LIFECYCLE } from '../lib/actions';
import { useRulesDraft } from '../hooks/useRulesDraft';
import { rulesPayload, sectionOfField, type RulesDraft } from '../lib/promotionRules';
import { promotionStatusOption } from '../lib/promotionsHub';
import { PROMOTION_TYPES } from '../lib/statuses';
import { DiscountSection } from '../components/DiscountSection';
import { RulePreview } from '../components/RulePreview';
import { TargetingSections } from '../components/TargetingSections';

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

function PickPromotion() {
  const navigate = useNavigate();
  return (
    <ErpPage
      size="default"
      icon={BadgePercentIcon}
      eyebrow="Promotions"
      title="Rules and targeting"
      description="Open a promotion to set its tiers, what it applies to, and who gets it."
    >
      <ErpSection
        title="Open a promotion"
        collapsible={false}
        padded
        className="mx-auto w-full max-w-lg"
      >
        <Field label="Promotion">
          <RefPicker
            entity="Promotion"
            name="promotion"
            label="Promotion"
            value=""
            onChange={(id) => {
              if (id)
                void navigate(
                  `${erpModulePath('promotions', 'rules')}?id=${encodeURIComponent(id)}`,
                );
            }}
            placeholder="Search by name"
            slashFocus
          />
        </Field>
      </ErpSection>
    </ErpPage>
  );
}

/**
 * `/erp/promotions/rules?id=…`: one promotion's rule (linear-erp
 * `PromotionTiersEditor` and `PromotionEntityMultiSelect`): spend tiers,
 * buy X get Y quantities, the discount and its cap, the products or
 * categories it covers, and the customer groups it is for, with a preview in
 * plain words and the lifecycle steps.
 */
export default function PromotionRulesPage() {
  const [rawId] = useQueryParam('id', '');
  const id = rawId.trim();
  if (!id) return <PickPromotion />;
  return <RulesScreen key={id} id={id} />;
}

function RulesScreen({ id }: { readonly id: string }) {
  const can = useErpCan();
  const toast = useToast();
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const promotion = useReviewResource(`entity:Promotion:rules:${id}`, (signal) =>
    getEntity('Promotion', id, signal),
  );
  const record = promotion.data;
  const rules = useRulesDraft(record);
  const [error, setError] = useState<{ field: string; message: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [pending, setPending] = useState<ErpEntityAction | null>(null);
  const [running, setRunning] = useState<string | null>(null);
  const busy = running !== null;
  const expandSection = useExpandSection();
  const formRef = useRef<HTMLFormElement>(null);
  const stepsRef = useRef<HTMLSpanElement>(null);

  const { current, dirty } = rules;
  const status = promotionStatusOption(record?.['status']);
  const finalized = status.value === 'expired' || status.value === 'cancelled';
  const mayEdit = can('promotions:update') && !finalized;
  const actions = LIFECYCLE.filter(
    (a) => (!a.from || a.from.includes(status.value)) && can(a.permission ?? 'promotions:edit'),
  );
  const { guard, prompt } = useUnsavedChanges(dirty, {
    title: 'Discard your changes?',
    body: 'The rules go back to how they were last saved.',
  });

  useEffect(() => {
    if (error?.field) focusFirstInvalid(formRef.current);
  }, [error]);

  useFocusRescue(stepsRef);

  if (!record || !current) {
    return (
      <ErpPage size="default" icon={BadgePercentIcon} eyebrow="Promotions" title="Promotion">
        {promotion.error ? (
          <RecordLoadFailed
            noun="promotion"
            record={promotion}
            back={{ to: erpModulePath('promotions', 'all'), label: 'All promotions' }}
          />
        ) : (
          <Skeleton className="h-96 w-full" ariaLabel="Loading the promotion" />
        )}
      </ErpPage>
    );
  }

  const set = (patch: Partial<RulesDraft>) => {
    if (!mayEdit || busy) return;
    rules.edit({ ...current, ...patch });
    setError(null);
  };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!mayEdit || !dirty || saving || busy) return;
    const result = rulesPayload(current);
    if (!result.ok) {
      setError({ field: result.field, message: result.error });
      const section = sectionOfField(result.field);
      if (section) expandSection(section);
      return;
    }
    setSaving(true);
    try {
      const editedAt = typeof record['updated_at'] === 'string' ? record['updated_at'] : undefined;
      await updateEntity('Promotion', id, result.payload, editedAt);
      toast.push('Promotion rules saved', 'success');
      rules.saved(record, current);
      invalidateErpResources('entity:Promotion:');
    } catch (err) {
      setError({ field: '', message: errorText(err, 'The rules were not saved.') });
    } finally {
      setSaving(false);
    }
  };

  const run = async (action: ErpEntityAction) => {
    if (busy || saving || dirty || !actions.includes(action)) return;
    setRunning(action.id);
    try {
      await action.run(record, {});
      toast.push(action.done, 'success');
      setPending(null);
      invalidateErpResources('entity:Promotion:');
    } catch (err) {
      toast.push(errorText(err, 'That step did not go through.'), 'error');
    } finally {
      setRunning(null);
    }
  };

  const errorOf = (field: string) =>
    error && field && error.field === field ? error.message : undefined;
  const leaveTo = (path: string) => (event: MouseEvent) => {
    if (!dirty) return;
    event.preventDefault();
    guard(() => void navigate(path));
  };
  const name = String(record['name'] ?? 'Promotion');
  const recordPath = `${erpModulePath('promotions', 'all')}?record=${encodeURIComponent(id)}`;
  const uses = Number(record['current_uses']) || 0;
  const cap = Number(record['max_uses']) || 0;

  return (
    <ErpPage
      size="default"
      icon={BadgePercentIcon}
      eyebrow="Promotion"
      title={name}
      description={`${PROMOTION_TYPES.find((t) => t.value === current.type)?.label ?? ''} · ${status.label} · ${cap ? `used ${formatCount(uses)} of ${countOf(cap, 'time')}` : `used ${countOf(uses, 'time')}`}`}
      actions={
        <>
          {can('promotions:update') && (
            <ButtonLink
              to={recordPath}
              variant="quiet"
              icon={<PencilIcon className="size-3.5" />}
              onClick={leaveTo(recordPath)}
            >
              Name, dates, and limits
            </ButtonLink>
          )}
          <span ref={stepsRef} className="contents">
            {actions.map((action) => (
              <Btn
                key={action.id}
                variant={action.danger ? 'danger' : 'ghost'}
                disabled={dirty || saving || (busy && running !== action.id)}
                loading={running === action.id}
                onClick={() => (action.confirm ? setPending(action) : void run(action))}
              >
                {action.label}
              </Btn>
            ))}
            <RefreshButton
              loading={promotion.loading}
              onClick={promotion.reload}
              updatedAt={promotion.updatedAt}
            />
          </span>
        </>
      }
    >
      <SplitView
        inspectorTitle="How it reads"
        inspectorWhat="the preview"
        prefKey="preview"
        width="20rem"
        inspector={<RulePreview draft={current} status={status} money={money} />}
        inspectorResetKeys={[id, current]}
      >
        <ErpStack
          as="form"
          ref={formRef}
          aria-label="Promotion rules"
          onSubmit={(event) => void save(event)}
        >
          <RecordAutomationBar entity="Promotion" recordLabel={name} record={record} />
          <DiscountSection draft={current} mayEdit={mayEdit && !busy} set={set} errorOf={errorOf} />

          <TargetingSections
            draft={current}
            mayEdit={mayEdit && !busy}
            set={set}
            errorOf={errorOf}
          />

          <ErpToolbar
            label="Save rules"
            sticky="bottom"
            start={
              <>
                <Link
                  to={erpModulePath('promotions')}
                  onClick={leaveTo(erpModulePath('promotions'))}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'rounded text-[var(--eh-ink)] hover:underline',
                  )}
                >
                  All promotions
                </Link>
                {status.value === 'active' && dirty && (
                  <p className={cn(chromeText.xs, 'text-warn')}>
                    This promotion is live: saved changes apply at checkout at once.
                  </p>
                )}
                {!mayEdit && (
                  <p className={cn(chromeText.xs, 'text-ink3')}>
                    {finalized
                      ? `This promotion is ${status.value} and can no longer be edited.`
                      : 'You can read these rules; changing them needs promotion edit access.'}
                  </p>
                )}
                {error && !error.field && <ErpFormError>{error.message}</ErpFormError>}
              </>
            }
            end={
              mayEdit && (
                <>
                  {dirty && (
                    <Btn
                      variant="ghost"
                      disabled={saving}
                      onClick={() =>
                        guard(() => {
                          rules.discard();
                          setError(null);
                        })
                      }
                    >
                      Discard
                    </Btn>
                  )}
                  <Btn type="submit" variant="primary" disabled={!dirty || busy} loading={saving}>
                    Save rules
                  </Btn>
                </>
              )
            }
          />
        </ErpStack>
      </SplitView>
      <ConfirmDialog
        open={pending !== null}
        title={pending ? `${pending.label} ${name}?` : ''}
        body={pending?.confirm ?? ''}
        confirmLabel={pending ? `${pending.label} promotion` : 'Confirm'}
        cancelLabel="Keep promotion"
        tone={pending?.danger ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={() => pending && void run(pending)}
        onClose={() => setPending(null)}
      />
      {prompt}
    </ErpPage>
  );
}
