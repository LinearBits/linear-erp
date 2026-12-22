// @vitest-environment happy-dom
import { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { countryHere } from './businessCountries';
import { CountryFields, countryReady, countryRequest, type CountryChoice } from './CountryFields';

const start: CountryChoice = { country: '', other: false, currency: '' };

function Form() {
  const [value, setValue] = useState(start);
  return (
    <>
      <CountryFields value={value} onChange={setValue} />
      <output>{JSON.stringify({ ready: countryReady(value), ...countryRequest(value) })}</output>
    </>
  );
}
const sent = () => JSON.parse(screen.getByRole('status').textContent ?? '');

describe('the country of a new workspace', () => {
  it('needs nothing more for a country the server knows', () => {
    render(<Form />);
    fireEvent.change(screen.getByLabelText(/^Country/), { target: { value: 'Egypt' } });
    expect(screen.getByText(/Uses EGP, 14% sales tax/)).toBeTruthy();
    expect(sent()).toEqual({ ready: true, country: 'Egypt' });
  });

  it('asks for the currency of any other country', () => {
    render(<Form />);
    fireEvent.change(screen.getByLabelText(/^Country/), { target: { value: '__other__' } });
    fireEvent.change(screen.getByLabelText(/^Country name/), { target: { value: 'Ghana' } });
    expect(sent().ready).toBe(false);
    fireEvent.change(screen.getByLabelText(/^Currency/), { target: { value: 'ghs' } });
    expect(sent()).toMatchObject({ ready: true, country: 'Ghana', currency: 'GHS' });
  });

  it('starts from the country the clock is set to', () => {
    expect(countryHere('Africa/Cairo')).toBe('Egypt');
    expect(countryHere('Pacific/Nauru')).toBe('');
  });
});
