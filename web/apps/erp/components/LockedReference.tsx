import { TextInput } from '@linearbits/sdk/ui';
import { UNAVAILABLE_LABEL, useRefLabels } from '@erp/hooks/useRefLabels';
import type { ErpEntityField } from '@erp/kit/entity';

export function LockedReference({
  field,
  value,
}: {
  readonly field: ErpEntityField;
  readonly value: string;
}) {
  const labels = useRefLabels([field], [{ [field.key]: value }]);
  return (
    <TextInput
      disabled
      aria-label={field.label}
      value={value ? (labels.get(value) ?? UNAVAILABLE_LABEL) : ''}
      className="border-border-control bg-field"
    />
  );
}
