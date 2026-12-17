import { describe, it, expect, beforeEach } from 'vitest';
import { formatMinor, formatQuantity, setInstruments } from './format';

describe('native units', () => {
  beforeEach(() => {
    setInstruments([
      { code: 'BBCA', name: 'BCA', kind: 'stock_idx', unit_label: 'lot', decimals: 0 },
      { code: 'BTC', name: 'Bitcoin', kind: 'crypto', unit_label: 'BTC', decimals: 8 },
      { code: 'GOLD', name: 'Gold', kind: 'metal', unit_label: 'gr', decimals: 4 },
      { code: 'SGD', name: 'SGD', kind: 'fiat', unit_label: 'SGD', decimals: 2 },
    ]);
  });
  it('formats lots, btc and gold with real quantities', () => {
    expect(formatQuantity(11, 'BBCA')).toBe('11 lot');
    expect(formatQuantity(205380, 'BTC')).toBe('0.00205380 BTC');
    expect(formatQuantity(130000, 'GOLD')).toBe('13.0000 gr');
  });
  it('never prints Rp for non-IDR instruments', () => {
    expect(formatMinor(11, 'BBCA')).toBe('11 lot');
    expect(formatMinor(1050, 'SGD')).toBe('10.50 SGD');
  });
  it('keeps IDR and USD behaviour', () => {
    expect(formatMinor(150000000, 'IDR')).toBe('Rp 1.500.000');
    expect(formatMinor(110000, 'USD')).toBe('$1,100.00');
  });
});
