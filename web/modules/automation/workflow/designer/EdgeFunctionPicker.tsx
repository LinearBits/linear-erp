import { Chip, Field, Hint, TextInput } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { erpModulePath } from '@erp/erpPaths';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { MONO_CLS, SELECT_CLS } from './fieldKit';

/** Picks one of the edge functions of the workspace: scripts of its own, kept in their own app. */
export function EdgeFunctionPicker({
  label,
  required,
  value,
  onValue,
}: {
  readonly label: string;
  readonly required: boolean;
  readonly value: unknown;
  readonly onValue: (value: string) => void;
}) {
  const catalog = useAutomationCatalog();
  const name = typeof value === 'string' ? value.trim() : '';

  if (catalog.error && !catalog.data)
    return (
      <>
        <Field label={label} required={required} hint="Its name, as in the Edge Functions app.">
          <TextInput
            className={MONO_CLS}
            value={name}
            placeholder="my_edge_function"
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
        <LoadFailed
          quiet
          what="the edge functions"
          error={catalog.error}
          onRetry={catalog.reload}
        />
      </>
    );

  const appOff = catalog.data?.modules['edge_functions'] === false;
  const functions = catalog.data?.edgeFunctions ?? [];
  const selected = functions.find((fn) => fn.name === name);
  const missing = Boolean(name && catalog.data && !selected);
  const problem = appOff
    ? 'The Edge Functions app is turned off for this workspace.'
    : missing
      ? 'This edge function no longer exists. Choose another one.'
      : selected && !selected.active
        ? 'It is not published yet. Publish it in Edge Functions before you turn this workflow on.'
        : undefined;

  return (
    <>
      <Field label={label} required={required} error={problem}>
        <select
          className={SELECT_CLS}
          value={name}
          disabled={!catalog.data || appOff}
          onChange={(e) => onValue(e.target.value)}
        >
          <option value="">
            {!catalog.data
              ? 'Loading edge functions…'
              : functions.length === 0
                ? 'No edge functions yet'
                : 'Choose an edge function'}
          </option>
          {missing && <option value={name}>{name}</option>}
          {functions.map((fn) => (
            <option key={fn.id} value={fn.name}>
              {fn.active ? fn.name : `${fn.name} (not published)`}
            </option>
          ))}
        </select>
      </Field>
      {selected && (
        <Hint>
          <span className="flex flex-wrap items-center gap-1.5">
            <Chip tone={selected.active ? 'good' : 'warn'} icon={null}>
              {selected.active ? 'Published' : 'Draft'}
            </Chip>
            {selected.description}
          </span>
          <span className="mt-1 block">Later steps can use what it answers.</span>
          <span className="mt-1.5 block">
            <ButtonLink to={erpModulePath('edge-functions')}>Open Edge Functions</ButtonLink>
          </span>
        </Hint>
      )}
    </>
  );
}
