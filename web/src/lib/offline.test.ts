import 'fake-indexeddb/auto';
import { describe, expect, it } from 'vitest';
import { enqueueOutbox, flushOutbox, listOutbox, loadReadCache, saveReadCache } from './offline';
import { formatMinor, parseHumanAmountToMinor } from './format';

describe('PWA Offline Read Cache & Outbox Seam', () => {
  it('hydrates cached balance sheet snapshots from IndexedDB', async () => {
    await saveReadCache('summary:ledger-1', { net_worth_minor: 7298704900 });
    const cached = await loadReadCache<{ net_worth_minor: number }>('summary:ledger-1');
    expect(cached?.net_worth_minor).toBe(7298704900);
  });

  it('queues offline quick-add entries and flushes them idempotently once online', async () => {
    const queued = await enqueueOutbox('ledger-1', {
      tx_date: '2026-12-15',
      ux_action: 'spend',
      amount_minor: 7500000,
      currency: 'IDR',
      from_account_id: 'acc-1',
      to_account_id: 'cat-1',
      description: 'Coffee',
      merchant: 'Kopi Kenangan',
    });

    expect(queued.payload.idempotency_key).toBe(queued.id);
    expect((await listOutbox()).length).toBe(1);

    // Simulate failed network attempt first -> item stays in outbox
    const failed = await flushOutbox(async () => {
      throw new Error('offline');
    });
    expect(failed.synced).toBe(0);
    expect(failed.remaining).toBe(1);

    // Simulate reconnect -> flushes cleanly with exact idempotency_key
    const sentKeys: string[] = [];
    const ok = await flushOutbox(async (_lid, payload) => {
      sentKeys.push(payload.idempotency_key || '');
    });
    expect(ok.synced).toBe(1);
    expect(ok.remaining).toBe(0);
    expect(sentKeys).toEqual([queued.id]);
  });

  it('parses Indonesian shorthand amounts and formats minor units cleanly', () => {
    expect(parseHumanAmountToMinor('120k')).toBe(12000000);
    expect(parseHumanAmountToMinor('1.5jt')).toBe(150000000);
    expect(formatMinor(1255000000, 'IDR')).toBe('Rp 12.550.000');
    expect(formatMinor(100000, 'USD')).toBe('$1,000.00');
  });
});
