import { useEffect, useRef, useState, type FormEvent } from 'react';
import { LayoutTemplateIcon } from 'lucide-react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { saveTemplatePartial } from '@erp-platform/api/platformApi';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ErpSection, ErpToolbar, useExpandSection } from '@erp/components/PageKit';
import { errorText, PARTIALS_ANCHOR } from '../lib/requests';

const SECTION_ID = 'your-partials';

/** Saves a new shared block (`{{> name}}`) the company's templates can include; Enter saves. */
export function PartialForm({ count }: { readonly count: number }) {
  const toast = useToast();
  const [name, setName] = useState('');
  const [body, setBody] = useState('');
  const [saving, setSaving] = useState(false);
  const nameRef = useRef<HTMLInputElement>(null);

  useUnsavedChanges(Boolean(name.trim() || body.trim()));

  const expandSection = useExpandSection();

  useEffect(() => {
    if (window.location.hash === `#${PARTIALS_ANCHOR}`) expandSection(SECTION_ID, PARTIALS_ANCHOR);
  }, [expandSection]);

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (saving || !name.trim() || !body.trim()) return;
    setSaving(true);
    try {
      await saveTemplatePartial({ name: name.trim(), content: body });
      // The fields stay editable while saving: a change typed meanwhile is the next partial.
      setName((current) => (current === name ? '' : current));
      setBody((current) => (current === body ? '' : current));
      toast.push('Partial saved', 'success');
      invalidateErpResources('templates:');
      nameRef.current?.focus();
    } catch (err) {
      toast.push(errorText(err, 'Could not save the partial.'), 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <ErpSection id={SECTION_ID} domId={PARTIALS_ANCHOR} title="Your partials" count={count} padded>
      <form onSubmit={(event) => void save(event)}>
        <ErpToolbar
          label="New partial"
          align="end"
          start={
            <>
              <Field label="Name" dense required className="min-w-[10rem] flex-1">
                <TextInput
                  ref={nameRef}
                  value={name}
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="bank_details"
                />
              </Field>
              <Field label="Markup" dense required className="min-w-[14rem] flex-[2]">
                <TextInput
                  value={body}
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => setBody(e.target.value)}
                  placeholder="<p>Pay to {{company.name}}</p>"
                />
              </Field>
            </>
          }
          end={
            <Btn
              type="submit"
              variant="ghost"
              icon={<LayoutTemplateIcon className="size-3.5" />}
              loading={saving}
              disabled={!name.trim() || !body.trim()}
            >
              Save partial
            </Btn>
          }
        />
      </form>
    </ErpSection>
  );
}
