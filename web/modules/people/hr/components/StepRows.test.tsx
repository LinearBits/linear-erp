// @vitest-environment happy-dom
import { useState } from 'react';
import { afterEach, expect, it } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { StepNumber } from './StepRows';

afterEach(cleanup);

function Percent() {
  const [value, setValue] = useState(2);
  return (
    <>
      <StepNumber label="Percent" value={value} onChange={setValue} />
      <button tabIndex={0} type="button" onClick={() => setValue(7)}>
        Reset to {value}
      </button>
    </>
  );
}

it('keeps a zero typed after the decimal point on the way to 1.05', () => {
  render(<Percent />);
  const input = screen.getByLabelText<HTMLInputElement>('Percent');
  const type = (value: string) => fireEvent.change(input, { target: { value } });
  type('1.0');
  expect(input.value).toBe('1.0');
  type('1.05');
  expect(input.value).toBe('1.05');
  fireEvent.click(screen.getByRole('button', { name: 'Reset to 1.05' }));
  expect(input.value).toBe('7');
  type('');
  fireEvent.blur(input);
  expect(input.value).toBe('0');
});
