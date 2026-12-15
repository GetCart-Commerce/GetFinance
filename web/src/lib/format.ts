export function formatMinor(minor: number, currency = 'IDR', compact = false): string {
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
