import { useState } from 'react';
import { BracesIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ChoicePicker, type Choice } from '../components/ChoicePicker';

/** Puts a field of the record, or an answer of an earlier step, into a text by its name. */
export function TemplateHelper({
  label,
  choices,
  onInsert,
}: {
  /** The text it helps with: "Message". */
  readonly label: string;
  readonly choices: readonly Choice[];
  readonly onInsert: (text: string) => void;
}) {
  const [choosing, setChoosing] = useState(false);
  if (choices.length === 0) return null;
  return (
    <>
      <button
        tabIndex={0}
        type="button"
        aria-expanded={choosing}
        aria-label={`Insert a field into ${label}`}
        onClick={() => setChoosing((shown) => !shown)}
        className={cn(
          focusRing,
          chromeText.xs,
          RADIUS_CTRL,
          'inline-flex items-center gap-1 self-start px-1 py-0.5 text-[var(--eh-ink)] hover:underline disabled:hidden',
        )}
      >
        <BracesIcon aria-hidden="true" className="size-3" />
        Insert a field
      </button>
      {choosing && (
        <ChoicePicker
          label={`Field to insert into ${label}`}
          placeholder="Search the fields"
          value=""
          choices={choices}
          openAtOnce
          onChange={(text) => {
            setChoosing(false);
            onInsert(text);
          }}
        />
      )}
    </>
  );
}
