import { describe, it, expect } from 'vitest';
import {
  connectionStatusTone,
  formatWindowLabel,
  partitionCatalog,
  scheduleStatusTone,
} from './agentHelpers';
import type { ConnectorProviderMeta } from './api';

describe('agentHelpers', () => {
  it('partitions active and upcoming catalog providers', () => {
    const providers: ConnectorProviderMeta[] = [
      { id: 'gmail', display_name: 'Gmail', description: 'Mail', status: 'active', auth_type: 'app_password' },
      { id: 'google_docs', display_name: 'Google Docs', description: 'Docs', status: 'coming_soon', auth_type: 'oauth2' },
      { id: 'gdrive', display_name: 'Google Drive', description: 'Drive', status: 'coming_soon', auth_type: 'oauth2' },
    ];
    const out = partitionCatalog(providers);
    expect(out.active.map((p) => p.id)).toEqual(['gmail']);
    expect(out.upcoming.map((p) => p.id)).toEqual(['google_docs', 'gdrive']);
  });

  it('formats schedule windows and status tones cleanly', () => {
    expect(formatWindowLabel()).toBe('Not run yet');
    expect(formatWindowLabel('2026-12-16T01:00:00Z', '2026-12-17T01:00:00Z')).toContain('->');
    expect(connectionStatusTone('connected')).toContain('emerald');
    expect(connectionStatusTone('expired')).toContain('amber');
    expect(connectionStatusTone('error')).toContain('rose');
    expect(scheduleStatusTone('active')).toContain('emerald');
    expect(scheduleStatusTone('paused')).toContain('amber');
  });
});
