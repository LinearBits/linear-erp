import { useEffect, useRef, useState } from 'react';
import { focusFirstInvalid } from '@erp/components/ErpFormError';

interface FieldError<F extends string> {
  readonly field: F;
  readonly message: string;
}

/**
 * A form's value error, shown on its own field (`errorOf(field)` as `Field`'s
 * `error`), with focus moved to the first invalid control after each failed
 * submit. Attach `formRef` to the `<form>`.
 */
export function useFieldErrors<F extends string>() {
  const formRef = useRef<HTMLFormElement>(null);
  const [failed, setFailed] = useState<FieldError<F> | null>(null);
  useEffect(() => {
    if (failed) focusFirstInvalid(formRef.current);
  }, [failed]);
  return {
    formRef,
    errorOf: (field: F): string | undefined =>
      failed?.field === field ? failed.message : undefined,
    fail: (field: F, message: string): void => setFailed({ field, message }),
    clear: (): void => setFailed(null),
  };
}
