import { useId, useRef, useState } from 'react';
import { Btn, Field, Select, TextArea, TextInput } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { TEMPLATE_AREAS, type TemplateDetails } from '../lib/templates';

const AREA_OPTIONS = [{ value: '', label: 'No area' }, ...TEMPLATE_AREAS];

/** The name, description and area of a template the company keeps. */
export function TemplateDetailsSheet({
  title,
  submitLabel = title,
  subtitle = 'Everyone in your company who can open workflows sees it.',
  namePlaceholder = 'Check large orders before they ship',
  aboutPlaceholder = 'When an order over 5,000 is confirmed, ask a supervisor before it is packed.',
  withArea = true,
  initial,
  busy,
  onClose,
  onSave,
}: {
  readonly title: string;
  readonly submitLabel?: string | undefined;
  readonly subtitle?: string | undefined;
  readonly namePlaceholder?: string | undefined;
  readonly aboutPlaceholder?: string | undefined;
  readonly withArea?: boolean | undefined;
  readonly initial: TemplateDetails;
  readonly busy: boolean;
  readonly onClose: () => void;
  readonly onSave: (details: TemplateDetails) => void;
}) {
  const id = useId();
  const nameRef = useRef<HTMLInputElement>(null);
  const [details, setDetails] = useState(initial);
  const [tried, setTried] = useState(false);
  const change = (patch: Partial<TemplateDetails>) => setDetails((prev) => ({ ...prev, ...patch }));
  const dirty =
    details.name !== initial.name ||
    details.description !== initial.description ||
    details.area !== initial.area;

  return (
    <Sheet
      open
      size="lg"
      onClose={onClose}
      title={title}
      subtitle={subtitle}
      dirty={dirty}
      busy={busy}
      footer={
        <>
          <SheetCancel />
          <Btn type="submit" form={id} variant="primary" loading={busy}>
            {busy ? 'Saving…' : submitLabel}
          </Btn>
        </>
      }
    >
      <ErpStack
        as="form"
        id={id}
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          // The sheet is portaled, but React still bubbles this to a form behind it.
          event.stopPropagation();
          if (busy) return;
          if (!details.name.trim()) {
            setTried(true);
            nameRef.current?.focus();
            return;
          }
          onSave(details);
        }}
      >
        <Field
          label="Name"
          required
          {...(tried && !details.name.trim() ? { error: 'Name the template' } : {})}
        >
          <TextInput
            ref={nameRef}
            value={details.name}
            disabled={busy}
            maxLength={120}
            placeholder={namePlaceholder}
            onChange={(event) => change({ name: event.target.value })}
          />
        </Field>
        <Field label="What it does" hint="One sentence is enough.">
          <TextArea
            rows={3}
            value={details.description}
            disabled={busy}
            placeholder={aboutPlaceholder}
            onChange={(event) => change({ description: event.target.value })}
          />
        </Field>
        {withArea && (
          <Field label="Area" hint="Helps people find it in the gallery.">
            <Select
              id="workflow-template-details-area"
              name="template-details-area"
              options={AREA_OPTIONS}
              value={details.area}
              disabled={busy}
              onChange={(event) => change({ area: event.target.value })}
            />
          </Field>
        )}
      </ErpStack>
    </Sheet>
  );
}
