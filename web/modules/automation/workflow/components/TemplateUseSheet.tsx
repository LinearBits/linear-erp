import { useId, useMemo, useRef, useState } from 'react';
import { TemplateFields, useTemplateDraft } from '@linearbits/shared/templates/ui';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { startsWith } from '../lib/templateOutline';
import { fillSettingText, settingProblem, settingVariables } from '../lib/templateSettings';
import { TEMPLATE_SOURCE_LABELS, type WorkflowTemplate } from '../lib/templates';
import { TemplateFacts, TemplateSteps } from './TemplateOutline';

export interface TemplateAnswers {
  readonly name: string;
  readonly settings: Readonly<Record<string, string>>;
}

/**
 * A template before it is used: what starts it, every step in plain words and
 * what it needs, with its key values to fill in. The sentences follow the
 * answers, so a limit or a wait is read back before the workflow exists.
 */
export function TemplateUseSheet({
  template,
  canUse,
  busy,
  onClose,
  onCreate,
}: {
  readonly template: WorkflowTemplate;
  readonly canUse: boolean;
  readonly busy: boolean;
  readonly onClose: () => void;
  readonly onCreate: (answers: TemplateAnswers) => void;
}) {
  const id = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [name, setName] = useState(template.name);
  const [tried, setTried] = useState(false);
  const questions = useMemo(
    () => ({
      id: template.id,
      // The form asks for the variables a payload uses, and the graph stays on the server.
      payload: template.settings.map((setting) => `{{${setting.key}}}`),
      variables: settingVariables(template.settings),
    }),
    [template],
  );
  const { variables, resolved, values, setValue, resetValue } = useTemplateDraft(questions);
  const problems: Record<string, string> = {};
  for (const setting of template.settings) {
    const problem = settingProblem(setting, values[setting.key] ?? '');
    if (problem) problems[setting.key] = problem;
  }
  const changed =
    name !== template.name ||
    template.settings.some((setting) => values[setting.key] !== setting.defaultValue);
  const description = template.settingTexts.description
    ? fillSettingText(template.settingTexts.description, template.settings, values)
    : template.description;

  const submit = () => {
    if (Object.keys(problems).length > 0) {
      setTried(true);
      window.requestAnimationFrame(() =>
        formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus(),
      );
      return;
    }
    onCreate({
      name: name.trim(),
      settings: Object.fromEntries(
        template.settings.map((setting) => [setting.key, (values[setting.key] ?? '').trim()]),
      ),
    });
  };

  return (
    <Sheet
      open
      size="lg"
      onClose={onClose}
      title={template.name}
      subtitle={`${TEMPLATE_SOURCE_LABELS[template.source]} template`}
      dirty={canUse && changed}
      discardBody="The values you filled in will be lost."
      busy={busy}
      footer={
        <>
          <SheetCancel>{canUse ? 'Cancel' : 'Close'}</SheetCancel>
          {canUse && (
            <Btn type="submit" form={`${id}-form`} variant="primary" loading={busy}>
              {busy ? 'Creating…' : 'Create workflow'}
            </Btn>
          )}
        </>
      }
    >
      <ErpStack
        as="form"
        ref={formRef}
        id={`${id}-form`}
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (canUse && !busy) submit();
        }}
      >
        <div className="flex flex-col gap-1">
          <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>
            {`Starts: ${startsWith(template, values)}`}
          </p>
          {description && <p className={cn(chromeText.sm, 'm-0 text-ink2')}>{description}</p>}
        </div>
        {canUse && (
          <Field label="Workflow name" hint="It is created switched off. You turn it on yourself.">
            <TextInput
              value={name}
              disabled={busy}
              placeholder={template.name}
              onChange={(event) => setName(event.target.value)}
            />
          </Field>
        )}
        {canUse && variables.length > 0 && (
          <section className="flex flex-col gap-2">
            <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Your values</h3>
            <TemplateFields
              variables={variables}
              resolved={resolved}
              onChange={setValue}
              onReset={resetValue}
              problems={tried ? problems : undefined}
              idPrefix={id}
              disabled={busy}
            />
          </section>
        )}
        <TemplateSteps template={template} values={values} />
        <TemplateFacts template={template} values={values} />
      </ErpStack>
    </Sheet>
  );
}
