import type { RecordActionPayload } from './api';

const DB_NAME = 'getfinance_offline_v1';
const DB_VERSION = 1;
const STORE_CACHE = 'read_cache';
const STORE_OUTBOX = 'outbox';

export interface OutboxItem {
  id: string; // deterministic idempotency_key
  ledgerId: string;
  payload: RecordActionPayload;
  createdAt: string;
}

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === 'undefined') {
      reject(new Error('IndexedDB unavailable'));
      return;
    }
    let settled = false;
    const timer = setTimeout(() => {
      if (!settled) {
        settled = true;
        reject(new Error('IndexedDB open timed out'));
      }
    }, 1500);

    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_CACHE)) {
        db.createObjectStore(STORE_CACHE, { keyPath: 'key' });
      }
      if (!db.objectStoreNames.contains(STORE_OUTBOX)) {
        db.createObjectStore(STORE_OUTBOX, { keyPath: 'id' });
      }
    };
    req.onblocked = () => {
      if (!settled) {
        settled = true;
        clearTimeout(timer);
        reject(new Error('IndexedDB blocked'));
      }
    };
    req.onsuccess = () => {
      if (settled) {
        req.result.close();
        return;
      }
      settled = true;
      clearTimeout(timer);
      resolve(req.result);
    };
    req.onerror = () => {
      if (!settled) {
        settled = true;
        clearTimeout(timer);
        reject(req.error);
      }
    };
  });
}

export async function saveReadCache<T>(key: string, value: T): Promise<void> {
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_CACHE, 'readwrite');
    tx.objectStore(STORE_CACHE).put({ key, value, updatedAt: new Date().toISOString() });
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
  db.close();
}

export async function loadReadCache<T>(key: string): Promise<T | null> {
  const db = await openDB();
  const res = await new Promise<T | null>((resolve, reject) => {
    const tx = db.transaction(STORE_CACHE, 'readonly');
    const req = tx.objectStore(STORE_CACHE).get(key);
    req.onsuccess = () => resolve(req.result ? (req.result.value as T) : null);
    req.onerror = () => reject(req.error);
  });
  db.close();
  return res;
}

export async function enqueueOutbox(ledgerId: string, payload: RecordActionPayload): Promise<OutboxItem> {
  const id = payload.idempotency_key || `gf-offline-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  const item: OutboxItem = {
    id,
    ledgerId,
    payload: { ...payload, idempotency_key: id },
    createdAt: new Date().toISOString(),
  };
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_OUTBOX, 'readwrite');
    tx.objectStore(STORE_OUTBOX).put(item);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
  db.close();
  return item;
}

export async function listOutbox(): Promise<OutboxItem[]> {
  const db = await openDB();
  const items = await new Promise<OutboxItem[]>((resolve, reject) => {
    const tx = db.transaction(STORE_OUTBOX, 'readonly');
    const req = tx.objectStore(STORE_OUTBOX).getAll();
    req.onsuccess = () => resolve((req.result as OutboxItem[]) || []);
    req.onerror = () => reject(req.error);
  });
  db.close();
  return items.sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

export async function removeOutboxItem(id: string): Promise<void> {
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_OUTBOX, 'readwrite');
    tx.objectStore(STORE_OUTBOX).delete(id);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
  db.close();
}

export async function clearOfflineStorage(): Promise<void> {
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction([STORE_CACHE, STORE_OUTBOX], 'readwrite');
    tx.objectStore(STORE_CACHE).clear();
    tx.objectStore(STORE_OUTBOX).clear();
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
  db.close();
}

export async function flushOutbox(
  sender: (ledgerId: string, payload: RecordActionPayload) => Promise<unknown>,
): Promise<{ synced: number; remaining: number }> {
  const items = await listOutbox();
  let synced = 0;
  for (const item of items) {
    try {
      await sender(item.ledgerId, item.payload);
      await removeOutboxItem(item.id);
      synced++;
    } catch (err) {
      // Stop on network failure and retry on next online event; skip non-network validation errors so later items still sync
      if (err instanceof TypeError || (typeof navigator !== 'undefined' && !navigator.onLine)) {
        break;
      }
    }
  }
  const left = await listOutbox();
  return { synced, remaining: left.length };
}
