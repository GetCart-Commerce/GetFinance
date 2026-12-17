export interface InstrumentInfo {
  code: string;
  name: string;
  kind: string;
  unit_label: string;
  decimals: number;
  custom?: boolean;
}

const registry = new Map<string, InstrumentInfo>();

export function setInstruments(items: InstrumentInfo[]): void {
  registry.clear();
  for (const i of items) registry.set(i.code, i);
}

export function getInstrument(code: string): InstrumentInfo | undefined {
  return registry.get(code);
}

/** Format a native quantity (minor units of the instrument) as "11 lot", "0.00205380 BTC", "13.0000 gr". */
export function formatQuantity(minor: number, code: string, unitLabel?: string, decimals?: number): string {
  const inst = registry.get(code);
  const d = decimals ?? inst?.decimals ?? 2;
  const label = unitLabel ?? inst?.unit_label ?? code;
  const sign = minor < 0 ? '-' : '';
  const abs = Math.abs(minor) / Math.pow(10, d);
  const num = abs.toLocaleString('en-US', { minimumFractionDigits: d, maximumFractionDigits: d });
  return `${sign}${num} ${label}`;
}

export function formatMinor(minor: number, currency = 'IDR', compact = false): string {
  if (currency !== 'IDR' && currency !== 'USD') {
    const inst = registry.get(currency);
    if (inst && inst.kind !== 'fiat') return formatQuantity(minor, currency);
    if (inst && inst.kind === 'fiat' && inst.code !== 'IDR') {
      const sgn = minor < 0 ? '-' : '';
      const v = Math.abs(minor) / 100;
      return `${sgn}${v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })} ${currency}`;
    }
  }
  const major = minor / 100;
  const sign = major < 0 ? '-' : '';
  const abs = Math.abs(major);

  if (currency === 'USD') {
    if (compact && abs >= 1000) {
      return `${sign}$${(abs / 1000).toFixed(1)}k`;
    }
    return `${sign}$${abs.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
  }

  if (compact) {
    if (abs >= 1_000_000_000) return `${sign}Rp ${(abs / 1_000_000_000).toFixed(2)}B`;
    if (abs >= 1_000_000) return `${sign}Rp ${(abs / 1_000_000).toFixed(2)}M`;
    if (abs >= 1_000) return `${sign}Rp ${Math.round(abs / 1_000)}k`;
  }
  return `${sign}Rp ${Math.round(abs).toLocaleString('id-ID')}`;
}

export function parseHumanAmountToMinor(raw: string): number {
  const s = raw.trim().toLowerCase().replace(/\s+/g, '');
  if (!s) return 0;
  const m = s.match(/^([\d.,]+)(jt|juta|m|rb|ribu|k)?$/);
  if (!m) {
    const digits = s.replace(/[^\d]/g, '');
    return digits ? Number(digits) * 100 : 0;
  }
  let numStr = m[1];
  const suffix = m[2] || '';
  if (suffix) {
    numStr = numStr.replace(',', '.');
  } else {
    numStr = numStr.replace(/\./g, '').replace(',', '.');
  }
  const base = Number(numStr);
  if (Number.isNaN(base) || base <= 0) return 0;
  let mult = 1;
  if (suffix === 'k' || suffix === 'rb' || suffix === 'ribu') mult = 1_000;
  if (suffix === 'jt' || suffix === 'juta' || suffix === 'm') mult = 1_000_000;
  return Math.round(base * mult * 100);
}

export function currentMonthISO(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
}

export function todayISO(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
}
