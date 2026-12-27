import { CopyIcon } from 'lucide-react';
import { Btn, Chip, Field, Hint, TextInput, useToast } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { erpModulePath } from '@erp/erpPaths';
import { writeTextToClipboard } from '@erp/components/CopyButton';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { MONO_CLS, SELECT_CLS } from './fieldKit';

export function edgeFunctionBranchCondition(stepId: string): string {
  return `{{ node["${stepId}"].outputs.result != null }}`;
}

/**
 * Dynamic picker for tenant Edge Functions (`edge-function` step), showing live
 * Published/Draft state, truncated SHA-256 digest, copyable branch expression,
 * and a deep link to the Edge Functions editor.
 */
export function EdgeFunctionPicker({
  label,
  required,
  value,
  stepId,
  onValue,
}: {
  readonly label: string;
  readonly required: boolean;
  readonly value: unknown;
  readonly stepId?: string | undefined;
  readonly onValue: (value: string) => void;
}) {
  const catalog = useAutomationCatalog();
  const toast = useToast();
  const name = typeof value === 'string' ? value.trim() : '';

  if (catalog.error) {
    return (
      <Field
        label={label}
        required={required}
        hint="Could not load Edge Functions catalog: enter the function name."
      >
        <TextInput
          className={MONO_CLS}
          value={name}
          placeholder="my_edge_function"
          onChange={(e) => onValue(e.target.value)}
        />
      </Field>
    );
  }

  const moduleEnabled = catalog.data?.modules['edge_functions'] !== false;
  const fns = catalog.data?.edgeFunctions ?? [];
  const selected = fns.find((f) => f.name === name);
  const missing = Boolean(name && catalog.data && !selected);
  const snippet = edgeFunctionBranchCondition(stepId ?? 'this_step');

  return (
    <>
      <Field
        label={label}
        required={required}
        error={
          !moduleEnabled
            ? 'The Edge Functions module is disabled for this workspace.'
            : missing
              ? 'This Edge Function does not exist in this workspace.'
              : selected && !selected.active
                ? 'Draft only — publish in Edge Functions before publishing this workflow; test runs preview the draft.'
                : undefined
        }
      >
        <select
          className={SELECT_CLS}
          value={name}
          disabled={!catalog.data || !moduleEnabled}
          onChange={(e) => onValue(e.target.value)}
        >
          <option value="">
            {!catalog.data
              ? 'Loading Edge Functions…'
              : fns.length === 0
                ? 'No Edge Functions yet'
                : 'Choose an Edge Function'}
          </option>
          {missing && <option value={name}>{name}</option>}
          {fns.map((fn) => (
            <option key={fn.id} value={fn.name}>
              {fn.name} ({fn.active ? 'Published' : 'Draft'})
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
            {selected.scriptSha256 && (
              <code className="text-[12px] text-ink3">
                sha256:{selected.scriptSha256.slice(0, 10)}
              </code>
            )}
          </span>
          {selected.description && <span className="mt-1 block">{selected.description}</span>}
          <span className="mt-1 block">
            Returns <code>result</code>. Branch on it with <code>{snippet}</code>.
          </span>
          <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
            <Btn
              size="xs"
              variant="quiet"
              icon={<CopyIcon aria-hidden="true" className="size-3" />}
              onClick={() => {
                void writeTextToClipboard(snippet).then((ok) =>
                  ok
                    ? toast.push('Branch condition copied', 'success')
                    : toast.push('Copy the expression from the hint above', 'info'),
                );
              }}
            >
              Copy branch condition
            </Btn>
            <ButtonLink to={erpModulePath('edge-functions')}>Open Edge Functions</ButtonLink>
          </span>
        </Hint>
      )}
    </>
  );
}
