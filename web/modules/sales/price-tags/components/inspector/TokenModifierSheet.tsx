import { useId } from 'react';
import { ChevronDownIcon } from 'lucide-react';
import { modifierIssues, tokenRanges } from '../../lib/bindings';
import { TOKEN_MODIFIERS, type ModifierHelp } from '../../lib/tokenModifiers';
import type { ProjectVariable } from '../../lib/types';
import { useSectionOpen } from './controls';
import type { JSX } from 'react';

/** Remembered with the inspector sections, closed until first opened. */
const MODIFIER_SHEET_ID = 'content.modifiers';

/** Modifier cheat sheet under the field picker; buttons edit the field at the cursor. */
export function TokenModifierSheet({
  content,
  variables,
  onAdd,
}: {
  content: string;
  variables?: readonly ProjectVariable[] | undefined;
  onAdd: (help: ModifierHelp) => void;
}): JSX.Element {
  const hasField = tokenRanges(content, variables).length > 0;
  const issues = modifierIssues(content, variables);
  const id = useId();
  const [open, setOpen] = useSectionOpen(MODIFIER_SHEET_ID, false);

  return (
    <>
      {issues.length > 0 ? (
        <ul className="token-modifiers__issues">
          {issues.map((issue) => (
            <li key={issue}>{issue}</li>
          ))}
        </ul>
      ) : null}
      <details
        className="token-modifiers"
        open={open}
        onToggle={(event) => {
          const next = event.currentTarget.open;
          if (next !== open) setOpen(next);
        }}
      >
        <summary className="token-modifiers__summary">
          <span>Format a field</span>
          <code dir="ltr">{'{name|upper}'}</code>
          <ChevronDownIcon className="token-modifiers__chevron" size={14} aria-hidden="true" />
        </summary>
        <p className="token-modifiers__hint">
          Add modifiers after the field name; they run left to right, as in{' '}
          <code dir="ltr">{'{name|title|truncate:24}'}</code>. Text after a colon can hold spaces
          and Arabic but not <code>|</code>, <code>{'{'}</code> or <code>{'}'}</code>.
        </p>
        <ul className="token-modifiers__list">
          {TOKEN_MODIFIERS.map((help) => (
            <li key={help.id}>
              <button
                tabIndex={!hasField ? -1 : 0}
                type="button"
                className="button button--small token-modifiers__add"
                disabled={!hasField}
                aria-describedby={`${id}-${help.id}`}
                onClick={() => onAdd(help)}
              >
                <code dir="ltr">|{help.snippet}</code>
              </button>
              <span id={`${id}-${help.id}`}>{help.description}</span>
            </li>
          ))}
        </ul>
        <p className="token-modifiers__hint">
          {hasField
            ? 'A button adds its modifier to the field at the cursor.'
            : 'Insert a field first, then add modifiers to it.'}
        </p>
      </details>
    </>
  );
}
