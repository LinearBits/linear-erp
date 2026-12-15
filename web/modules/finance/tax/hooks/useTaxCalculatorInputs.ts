import { useState } from 'react';

/**
 * What the viewer typed into the tax calculator: the zone, the tax category,
 * and the net amount. Kept by the page so the inputs outlive a hidden inspector.
 */
export function useTaxCalculatorInputs() {
  const [zoneId, setZoneId] = useState('');
  const [category, setCategory] = useState('');
  const [amount, setAmount] = useState('100');
  return { zoneId, setZoneId, category, setCategory, amount, setAmount } as const;
}

export type TaxCalculatorInputs = ReturnType<typeof useTaxCalculatorInputs>;
