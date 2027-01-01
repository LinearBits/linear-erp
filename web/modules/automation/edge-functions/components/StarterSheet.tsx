import { useEffect, useId, useRef, useState } from 'react';
import { ArrowLeftIcon, CheckIcon } from 'lucide-react';
import { TemplateFields, TemplateGallery, useTemplateDraft } from '@linearbits/shared/templates/ui';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { countOf } from '@erp/kit/format';
import {
  settingProblem,
  STARTER_TEMPLATES,
  withSettings,
  type StarterTemplate,
} from '../lib/templates';
import { STARTER_CATEGORIES } from '../lib/starterTypes';

const NO_STARTER = { id: '', payload: [], variables: [] } as const;

function CodeBlock({ label, code }: { readonly label: string; readonly code: string }) {
  const id = useId();
  return (
    <figure className="m-0 flex min-w-0 flex-col gap-1">
      <figcaption id={id} className={cn(chromeText.xs, 'font-medium text-ink3')}>
        {label}
      </figcaption>
      <pre
        tabIndex={0}
        aria-labelledby={id}
        dir="ltr"
        className="m-0 max-h-56 overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-2 font-mono text-xs leading-5 text-ink"
      >
        {code}
      </pre>
    </figure>
  );
}

/**
 * Ready functions to start from. Each shows what it does, its own settings and
 * a sample with the result it gives, before any of it reaches the editor.
 */
export function StarterSheet({
  open,
  replaces,
  onClose,
  onUse,
}: {
  readonly open: boolean;
  /** The saved function whose code a starter would replace. */
  readonly replaces: string | null;
  readonly onClose: () => void;
  readonly onUse: (starter: StarterTemplate) => void;
}) {
  const [chosen, setChosen] = useState<StarterTemplate | null>(null);
  const [tried, setTried] = useState(false);
  const idPrefix = useId();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const galleryRef = useRef<HTMLDivElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const draft = useTemplateDraft(chosen ?? NO_STARTER);
  const { resetAll } = draft;

  useEffect(() => {
    if (open) return;
    setChosen(null);
    setTried(false);
    resetAll();
  }, [open, resetAll]);

  const problems: Record<string, string> = {};
  for (const setting of chosen?.settings ?? []) {
    const problem = settingProblem(setting, draft.values[setting.key] ?? '');
    if (problem) problems[setting.key] = problem;
  }
  const ready = Object.keys(problems).length === 0;
  const filled = chosen ? withSettings(chosen, draft.values) : null;
  const changed = filled !== null && filled.body !== chosen?.body;

  const choose = (starter: StarterTemplate) => {
    setChosen(starter);
    setTried(false);
    window.requestAnimationFrame(() => headingRef.current?.focus());
  };
  const back = () => {
    setChosen(null);
    window.requestAnimationFrame(() => galleryRef.current?.focus());
  };
  const use = () => {
    if (!filled) return;
    if (ready) {
      onUse(filled);
      return;
    }
    setTried(true);
    window.requestAnimationFrame(() =>
      formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus(),
    );
  };

  return (
    <Sheet
      open={open}
      size="lg"
      onClose={onClose}
      dirty={changed}
      discardBody="The settings you filled in will be lost."
      title={chosen ? chosen.label : 'Function starters'}
      subtitle={
        chosen
          ? 'Function starter'
          : `${countOf(STARTER_TEMPLATES.length, 'ready function')} to start from`
      }
      footer={
        chosen ? (
          <>
            <Btn
              variant="quiet"
              icon={<ArrowLeftIcon className="size-3.5 rtl:-scale-x-100" />}
              onClick={back}
            >
              All starters
            </Btn>
            <Btn
              type="submit"
              form={`${idPrefix}-form`}
              variant="primary"
              icon={<CheckIcon className="size-3.5" />}
            >
              Use this starter
            </Btn>
          </>
        ) : undefined
      }
    >
      {chosen && filled ? (
        <ErpStack
          as="form"
          ref={formRef}
          id={`${idPrefix}-form`}
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            use();
          }}
          className={chromeText.sm}
        >
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
            <div className="flex min-w-0 flex-col gap-4">
              <section className="flex flex-col gap-1.5">
                <h3
                  ref={headingRef}
                  tabIndex={-1}
                  className={cn(chromeText.sm, 'm-0 font-semibold text-ink outline-none')}
                >
                  What it does
                </h3>
                <p className="m-0 text-ink2">{chosen.description}</p>
                <ol className="m-0 flex list-decimal flex-col gap-0.5 ps-5 text-ink2">
                  {chosen.steps.map((step) => (
                    <li key={step}>{step}</li>
                  ))}
                </ol>
              </section>
              {chosen.settings.length > 0 && (
                <section className="flex flex-col gap-1.5">
                  <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Your settings</h3>
                  <TemplateFields
                    variables={draft.variables}
                    resolved={draft.resolved}
                    onChange={draft.setValue}
                    onReset={draft.resetValue}
                    problems={tried ? problems : undefined}
                    idPrefix={idPrefix}
                  />
                </section>
              )}
            </div>
            <div className="flex min-w-0 flex-col gap-4">
              <section className="flex flex-col gap-2">
                <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Example</h3>
                <CodeBlock label="Sample input" code={chosen.sample} />
                <CodeBlock
                  label={changed ? 'Result with the settings it came with' : 'Result'}
                  code={chosen.result}
                />
              </section>
              <details>
                <summary
                  tabIndex={0}
                  className={cn(chromeText.sm, 'cursor-pointer font-medium text-ink2')}
                >
                  See the code
                </summary>
                <div className="mt-2">
                  <CodeBlock label="Handler source" code={filled.body} />
                </div>
              </details>
            </div>
          </div>
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {replaces
              ? `This replaces the code of ${replaces} in the editor. Nothing changes for live runs until you save.`
              : 'It opens in the editor with the sample ready to test. Nothing is saved yet.'}
          </p>
        </ErpStack>
      ) : (
        <div ref={galleryRef} tabIndex={-1} className="outline-none">
          <TemplateGallery
            templates={STARTER_TEMPLATES}
            categories={STARTER_CATEGORIES}
            onPick={choose}
            searchLabel="Search starters"
            searchPlaceholder="Points, delivery, CSV"
            renderPreview={(starter) => (
              <code className="line-clamp-3 font-mono text-[12px] leading-relaxed break-words text-ink3">
                {starter.result.replace(/\s+/g, ' ')}
              </code>
            )}
            renderMeta={(starter) =>
              starter.settings.length > 0 ? countOf(starter.settings.length, 'setting') : null
            }
          />
        </div>
      )}
    </Sheet>
  );
}
