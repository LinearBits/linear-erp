import { useRef } from 'react';
import { useFocusRescue } from '@erp/components/focusRescue';

/**
 * Keeps the keyboard in a part of the step settings when the button it was on
 * goes away: on the line that takes the place of a removed one, else on the
 * first control of the part.
 */
export function useSettingsFocus() {
  const ref = useRef<HTMLDivElement>(null);
  useFocusRescue(ref, { control: '[data-remove-line]' });
  return ref;
}
