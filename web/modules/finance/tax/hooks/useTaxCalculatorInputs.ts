import { useState } from 'react';

/**
 * What the viewer typed into the tax calculator: the zone, the tax category,
 * amount, price basis and comparison zone. The inputs outlive a hidden inspector.
 */
export function useTaxCalculatorInputs() {
  const [zoneId, setZoneId] = useState('');
  const [category, setCategory] = useState('');
  const [amount, setAmount] = useState('100');
  const [included, setIncluded] = useState(false);
  const [comparison, setComparison] = useState('');
  return {
    zoneId,
    setZoneId,
    category,
    setCategory,
    amount,
    setAmount,
    included,
    setIncluded,
    comparison,
    setComparison,
  } as const;
}

export type TaxCalculatorInputs = ReturnType<typeof useTaxCalculatorInputs>;
