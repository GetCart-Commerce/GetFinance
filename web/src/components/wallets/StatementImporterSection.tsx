import React, { useEffect, useState } from 'react';
import { AlertTriangle, CheckCircle2, FileText, Upload } from 'lucide-react';
import { api, type ParsedStatement } from '../../lib/api';
import { formatMinor } from '../../lib/format';
import { Button, Card } from '../ui';

interface StatementImporterSectionProps {
  ledgerId: string;
  onRefreshAll: () => void;
}

export function StatementImporterSection({ ledgerId, onRefreshAll }: StatementImporterSectionProps) {
  const [useAiFallback, setUseAiFallback] = useState(false);
  const [previewStmts, setPreviewStmts] = useState<ParsedStatement[] | null>(null);
  const [importBusy, setImportBusy] = useState(false);
  const [importMsg, setImportMsg] = useState('');
  const [importError, setImportError] = useState('');
  const [importHistory, setImportHistory] = useState<any[]>([]);

  useEffect(() => {
    api
      .listImports(ledgerId)
      .then((r) => setImportHistory(r.imports || []))
      .catch(() => {});
  }, [ledgerId]);

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setImportBusy(true);
    setImportError('');
    setImportMsg('');
    setPreviewStmts(null);
    try {
      const res = await api.previewImport(ledgerId, file, useAiFallback);
      setPreviewStmts(res.statements || []);
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Failed to parse statement');
    } finally {
      setImportBusy(false);
      e.target.value = '';
    }
  };

  const handleCommitImport = async () => {
    if (!previewStmts || previewStmts.length === 0) return;
    setImportBusy(true);
    setImportError('');
    try {
      const res = await api.commitImport(ledgerId, previewStmts);
      setImportMsg(
        `Committed ${res.committed_entries} entries (${res.skipped_duplicates} duplicates skipped, ${res.excluded_logged} non-economic items audited).`,
      );
      setPreviewStmts(null);
      onRefreshAll();
      api
        .listImports(ledgerId)
        .then((r) => setImportHistory(r.imports || []))
        .catch(() => {});
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Commit failed');
    } finally {
      setImportBusy(false);
    }
  };

  return (
    <Card className="space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <Upload className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <h2 className="text-sm font-bold text-ink">Bank Statement Importer (PDF / CSV)</h2>
          </div>
          <p className="text-xs text-muted mt-0.5">
            Deterministic parsers for BCA CC, BCA Tahapan (+ Pokets &amp; USD Valas), CIMB Payroll, CIMB OCTO Pay, and CSV.
          </p>
        </div>
        <label className="inline-flex items-center justify-center gap-2 min-h-11 px-4 rounded-xl bg-accent hover:bg-accent-hover text-white text-xs sm:text-sm font-semibold cursor-pointer self-start sm:self-auto transition">
          <Upload className="w-3.5 h-3.5" />
          <span>{importBusy ? 'Parsing...' : 'Upload PDF or CSV'}</span>
          <input
            type="file"
            accept=".pdf,.csv"
            onChange={handleFileChange}
            className="hidden"
            disabled={importBusy}
          />
        </label>
      </div>

      <label className="inline-flex items-center gap-2 text-xs text-slate-600 dark:text-slate-300 cursor-pointer">
        <input
          type="checkbox"
          checked={useAiFallback}
          onChange={(e) => setUseAiFallback(e.target.checked)}
          className="rounded accent-emerald-600"
        />
        <span>Allow BYOK AI fallback if PDF bank format is unrecognized</span>
      </label>

      {importError && (
        <div
          role="alert"
          className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-xl"
        >
          {importError}
        </div>
      )}
      {importMsg && (
        <div
          role="status"
          className="text-xs text-emerald-800 dark:text-emerald-300 bg-emerald-50 dark:bg-emerald-950/50 p-3 rounded-xl"
        >
          {importMsg}
        </div>
      )}

      {/* Preview Table */}
      {previewStmts && previewStmts.length > 0 && (
        <div className="rounded-2xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-800/50 p-4 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-bold text-ink">
              Preview: {previewStmts.length} statement section(s) ready
            </div>
            <Button variant="secondary" size="sm" onClick={handleCommitImport} disabled={importBusy}>
              {importBusy ? 'Committing...' : 'Commit to Ledger'}
            </Button>
          </div>
          <div className="space-y-2">
            {previewStmts.map((st, idx) => {
              const econCount = st.transactions.filter((t) => !t.is_excluded).length;
              const exclCount = st.transactions.filter((t) => t.is_excluded).length;
              const balanced = st.residual_minor === 0;
              return (
                <div
                  key={idx}
                  className="rounded-xl bg-surface border border-slate-200 dark:border-slate-800 p-3 flex flex-wrap items-center justify-between gap-2 text-xs"
                >
                  <div>
                    <div className="font-bold text-ink">
                      {st.account} {st.sub_account ? `(${st.sub_account})` : ''} &middot; {st.period}
                    </div>
                    <div className="text-muted tabular-nums mt-0.5">
                      {econCount} economic &middot; {exclCount} excluded &middot; Closing{' '}
                      {formatMinor(st.closing_minor, st.currency)}
                    </div>
                  </div>
                  <span
                    className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-full font-bold tabular-nums ${
                      balanced
                        ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300'
                        : 'bg-amber-100 text-amber-800 dark:bg-amber-950/70 dark:text-amber-300'
                    }`}
                  >
                    {balanced ? (
                      <CheckCircle2 className="w-3.5 h-3.5" />
                    ) : (
                      <AlertTriangle className="w-3.5 h-3.5" />
                    )}
                    Residual: {formatMinor(st.residual_minor, st.currency)}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Past Imports Audit Log */}
      {importHistory.length > 0 && (
        <div className="pt-2 border-t border-slate-100 dark:border-slate-800">
          <div className="text-xs font-semibold uppercase tracking-wider text-muted mb-2">
            Recent Statement Imports
          </div>
          <div className="space-y-1.5">
            {importHistory.slice(0, 5).map((imp) => (
              <div key={imp.id} className="flex items-center justify-between text-xs py-1">
                <div className="flex items-center gap-2 min-w-0">
                  <FileText className="w-3.5 h-3.5 text-muted shrink-0" />
                  <span className="truncate font-medium text-slate-700 dark:text-slate-200">
                    {imp.account_label} {imp.sub_account ? `(${imp.sub_account})` : ''} &middot; {imp.period}
                  </span>
                </div>
                <span className="text-xs text-emerald-700 dark:text-emerald-400 tabular-nums shrink-0 font-semibold">
                  {imp.economic_count} tx &middot; Res {formatMinor(imp.residual_minor, imp.currency)}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}
    </Card>
  );
}
