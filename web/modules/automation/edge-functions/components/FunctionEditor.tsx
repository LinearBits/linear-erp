import type { FormEvent, Ref } from 'react';
import { CopyIcon, FileCode2Icon, SaveIcon, SparklesIcon, Trash2Icon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, TextArea, TextInput } from '@linearbits/sdk/ui';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { countOf } from '@erp/kit/format';
import type { FunctionDraft } from '../lib/functions';
import { STARTER_TEMPLATES, type StarterTemplate } from '../lib/templates';

export function FunctionEditor({
  draft,
  onChange,
  onApplyTemplate,
  onSave,
  onClone,
  onDelete,
  canManage,
  saving,
  dirty,
  wrap,
  nameRef,
}: {
  readonly draft: FunctionDraft;
  readonly onChange: (patch: Partial<FunctionDraft>) => void;
  readonly onApplyTemplate: (template: StarterTemplate) => void;
  readonly onSave: () => void;
  readonly onClone: () => void;
  readonly onDelete?: (() => void) | undefined;
  readonly canManage: boolean;
  readonly saving: boolean;
  readonly dirty: boolean;
  readonly wrap: boolean;
  /** The name field, so the page can focus it after a clone or an unnamed save. */
  readonly nameRef: Ref<HTMLInputElement>;
}) {
  const lineCount = draft.body.split('\n').length;
  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    onSave();
  };

  return (
    <ErpSection
      id="editor"
      title={draft.id ? `Editor · ${draft.name}` : 'New edge function'}
      icon={FileCode2Icon}
      padded
      landmark
      resetKeys={[draft.id]}
      actions={
        dirty || (canManage && draft.id) ? (
          <>
            {dirty && (
              <Chip tone="warn" icon={null}>
                Unsaved
              </Chip>
            )}
            {canManage && draft.id && (
              <>
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<CopyIcon className="size-3" />}
                  onClick={onClone}
                >
                  Clone
                </Btn>
                {onDelete && (
                  <Btn
                    size="xs"
                    variant="danger"
                    icon={<Trash2Icon className="size-3" />}
                    onClick={onDelete}
                  >
                    Delete
                  </Btn>
                )}
              </>
            )}
          </>
        ) : undefined
      }
    >
      <ErpStack as="form" tight onSubmit={handleSubmit} className="@container">
        <ErpToolbar
          label="Starter templates"
          start={
            <>
              <span className={cn(chromeText.xs, 'flex items-center gap-1 text-ink3')}>
                <SparklesIcon className="size-3" aria-hidden="true" />
                Starters:
              </span>
              {STARTER_TEMPLATES.map((template) => (
                <Btn
                  key={template.name}
                  size="xs"
                  variant="quiet"
                  title={template.description}
                  onClick={() => onApplyTemplate(template)}
                >
                  {template.label}
                </Btn>
              ))}
            </>
          }
        />
        <div className="grid gap-[var(--erp-gap,0.5rem)] @lg:grid-cols-2">
          <Field
            label="Function name"
            hint="Workflows and webhooks invoke the function by this name."
            required
            dense
          >
            <TextInput
              ref={nameRef}
              value={draft.name}
              onChange={(e) => onChange({ name: e.target.value })}
              placeholder="calculate-loyalty-bonus"
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              required
            />
          </Field>
          <Field label="Description" dense>
            <TextInput
              value={draft.description}
              onChange={(e) => onChange({ description: e.target.value })}
              placeholder="Short summary of what this handler does"
              autoComplete="off"
            />
          </Field>
        </div>
        <ErpSwitch
          label="Enabled for live invocation"
          checked={draft.active}
          onChange={(active) => onChange({ active })}
          className="w-fit"
        />
        <Field label="Handler source" hint={`${countOf(lineCount, 'line')} · ⌘S to save`} dense>
          <TextArea
            rows={14}
            value={draft.body}
            onChange={(e) => onChange({ body: e.target.value })}
            wrap={wrap ? 'soft' : 'off'}
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            className="resize-y font-mono text-xs leading-5"
          />
        </Field>
        {canManage && (
          <Btn
            type="submit"
            variant="primary"
            icon={<SaveIcon className="size-3.5" />}
            loading={saving}
            disabled={!draft.name.trim()}
            aria-keyshortcuts="Meta+S Control+S"
            data-print="hide"
            className="self-start"
          >
            {draft.id ? 'Save function' : 'Create function'}
          </Btn>
        )}
      </ErpStack>
    </ErpSection>
  );
}
