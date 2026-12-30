import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Bot,
  Send,
  Plug,
  Check,
  X,
  Clock,
  ChevronDown,
  ChevronUp,
  PauseCircle,
  Trash2,
  Plus,
  Sparkles,
  CheckCheck,
  Wrench,
  Settings,
  AlertCircle,
  Copy,
} from 'lucide-react';
import {
  api,
  type AgentConversation,
  type AgentMessageRecord,
  type AgentSchedule,
  type AgentScheduleRun,
  type AgentToolStep,
  type ConnectionItem,
  type Ledger,
  type StagedEntry,
} from '../lib/api';
import { formatMinor } from '../lib/format';
import { formatShortDateTime, formatWindowLabel, scheduleStatusTone } from '../lib/agentHelpers';
import { ChatMarkdown } from '../components/ChatMarkdown';

interface AgentPageProps {
  activeLedger: Ledger;
  onOpenConnections: () => void;
  onOpenSettings: () => void;
  onRefreshLedger: () => void;
  onNotify: (msg: string) => void;
}

type AgentTab = 'chat' | 'review' | 'schedules';

const STARTER_PROMPTS = [
  'Scrape Gmail transactions (last 7 days)',
  'Create a daily Gmail sync schedule',
  "Audit this month's spending",
];

export function AgentPage({
  activeLedger,
  onOpenConnections,
  onOpenSettings,
  onRefreshLedger,
  onNotify,
}: AgentPageProps) {
  const [tab, setTab] = useState<AgentTab>('chat');
  const [hasAIConfig, setHasAIConfig] = useState<boolean | null>(null);
  const [connections, setConnections] = useState<ConnectionItem[]>([]);

  // Chat state
  const [conversations, setConversations] = useState<AgentConversation[]>([]);
  const [activeConvId, setActiveConvId] = useState<string>('');
  const [messages, setMessages] = useState<AgentMessageRecord[]>([]);
  const [mode, setMode] = useState<'review_queue' | 'auto_post'>('review_queue');
  const [draft, setDraft] = useState('');
  const [sending, setSending] = useState(false);
  const [chatError, setChatError] = useState('');
  const [lastStagedBanner, setLastStagedBanner] = useState(0);
  const [expandedSteps, setExpandedSteps] = useState<Record<string, boolean>>({});
  const [copiedMsgId, setCopiedMsgId] = useState('');
  const messagesEndRef = useRef<HTMLDivElement | null>(null);

  // Review queue state
  const [stagedEntries, setStagedEntries] = useState<StagedEntry[]>([]);
  const [stagedFilter, setStagedFilter] = useState<'pending' | 'approved' | 'rejected' | 'all'>('pending');
  const [pendingCount, setPendingCount] = useState(0);
  const [busyStagedId, setBusyStagedId] = useState('');
  const [approvingAll, setApprovingAll] = useState(false);

  // Schedules state (Read, Stop/Pause, Delete ONLY - no human create/edit UI)
  const [schedules, setSchedules] = useState<AgentSchedule[]>([]);
  const [expandedScheduleId, setExpandedScheduleId] = useState('');
  const [runsBySchedule, setRunsBySchedule] = useState<Record<string, AgentScheduleRun[]>>({});
  const [busyScheduleId, setBusyScheduleId] = useState('');

  const canEdit = activeLedger.role === 'owner' || activeLedger.role === 'editor';

  const loadMeta = useCallback(async () => {
    const [aiRes, connRes, convRes, pendingRes, schedRes] = await Promise.allSettled([
      api.getAIConfig(),
      api.listConnections(activeLedger.id),
      api.listAgentConversations(activeLedger.id),
      api.listStagedEntries(activeLedger.id, 'pending'),
      api.listSchedules(activeLedger.id),
    ]);
    if (aiRes.status === 'fulfilled') setHasAIConfig(Boolean(aiRes.value.config));
    if (connRes.status === 'fulfilled') setConnections(connRes.value.connections || []);
    if (convRes.status === 'fulfilled') setConversations(convRes.value.conversations || []);
    if (pendingRes.status === 'fulfilled') {
      const list = pendingRes.value.staged_entries || [];
      setPendingCount(list.length);
      if (stagedFilter === 'pending') setStagedEntries(list);
    }
    if (schedRes.status === 'fulfilled') setSchedules(schedRes.value.schedules || []);
  }, [activeLedger.id, stagedFilter]);

  useEffect(() => {
    setActiveConvId('');
    setMessages([]);
    loadMeta();
  }, [activeLedger.id, loadMeta]);

  const loadStaged = useCallback(
    async (statusFilter = stagedFilter) => {
      try {
        const res = await api.listStagedEntries(activeLedger.id, statusFilter);
        setStagedEntries(res.staged_entries || []);
        if (statusFilter === 'pending') {
          setPendingCount((res.staged_entries || []).length);
        } else {
          const p = await api.listStagedEntries(activeLedger.id, 'pending');
          setPendingCount((p.staged_entries || []).length);
        }
      } catch (err) {
        onNotify(err instanceof Error ? err.message : 'Failed to load review queue');
      }
    },
    [activeLedger.id, stagedFilter, onNotify],
  );

  useEffect(() => {
    loadStaged(stagedFilter);
  }, [stagedFilter, loadStaged]);

  useEffect(() => {
    if (tab !== 'chat' || (messages.length === 0 && !sending)) return;
    const prefersReducedMotion =
      typeof window !== 'undefined' &&
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    messagesEndRef.current?.scrollIntoView({
      behavior: prefersReducedMotion ? 'auto' : 'smooth',
      block: 'end',
    });
  }, [messages, sending, tab]);

  const handleCopyMessage = async (msgId: string, content: string) => {
    try {
      await navigator.clipboard.writeText(content);
      setCopiedMsgId(msgId);
      window.setTimeout(() => {
        setCopiedMsgId((prev) => (prev === msgId ? '' : prev));
      }, 2000);
    } catch {
      onNotify('Failed to copy response');
    }
  };

  const selectConversation = async (convId: string) => {
    setActiveConvId(convId);
    setChatError('');
    if (!convId) {
      setMessages([]);
      return;
    }
    try {
      const res = await api.getAgentConversation(activeLedger.id, convId);
      setMessages(res.messages || []);
    } catch (err) {
      setChatError(err instanceof Error ? err.message : 'Failed to load conversation');
    }
  };

  const handleSend = async (promptText?: string) => {
    const text = (promptText ?? draft).trim();
    if (!text || sending) return;
    setSending(true);
    setChatError('');
    setLastStagedBanner(0);
    if (!promptText) setDraft('');

    const optimisticUser: AgentMessageRecord = {
      id: `tmp-u-${Date.now()}`,
      conversation_id: activeConvId,
      role: 'user',
      content: text,
      created_at: new Date().toISOString(),
    };
    setMessages((prev) => [...prev, optimisticUser]);

    try {
      const res = await api.agentChat(activeLedger.id, {
        conversation_id: activeConvId || undefined,
        message: text,
        mode,
      });
      setActiveConvId(res.conversation_id);
      const assistantMsg: AgentMessageRecord = {
        id: `tmp-a-${Date.now()}`,
        conversation_id: res.conversation_id,
        role: 'assistant',
        content: res.reply,
        tool_steps: res.tool_steps || [],
        created_at: new Date().toISOString(),
      };
      setMessages((prev) => [...prev, assistantMsg]);
      if (res.entries_staged > 0) setLastStagedBanner(res.entries_staged);
      if (res.entries_created > 0) onRefreshLedger();
      await loadMeta();
    } catch (err) {
      setChatError(err instanceof Error ? err.message : 'Agent request failed');
    } finally {
      setSending(false);
    }
  };

  const handleDeleteConversation = async () => {
    if (!activeConvId) return;
    try {
      await api.deleteAgentConversation(activeLedger.id, activeConvId);
      setActiveConvId('');
      setMessages([]);
      await loadMeta();
      onNotify('Conversation deleted.');
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to delete conversation');
    }
  };

  const handleApproveOne = async (id: string) => {
    setBusyStagedId(id);
    try {
      await api.approveStagedEntry(activeLedger.id, id);
      onNotify('Transaction approved and posted to ledger.');
      onRefreshLedger();
      await loadStaged(stagedFilter);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to approve staged entry');
    } finally {
      setBusyStagedId('');
    }
  };

  const handleApproveAll = async () => {
    setApprovingAll(true);
    try {
      const res = await api.approveAllStagedEntries(activeLedger.id);
      onNotify(`Approved ${res.approved_count} staged transaction(s).`);
      onRefreshLedger();
      await loadStaged(stagedFilter);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to approve all entries');
    } finally {
      setApprovingAll(false);
    }
  };

  const handleRejectOne = async (id: string) => {
    setBusyStagedId(id);
    try {
      await api.rejectStagedEntry(activeLedger.id, id);
      onNotify('Transaction rejected.');
      await loadStaged(stagedFilter);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to reject staged entry');
    } finally {
      setBusyStagedId('');
    }
  };

  const handleToggleScheduleRuns = async (scheduleId: string) => {
    if (expandedScheduleId === scheduleId) {
      setExpandedScheduleId('');
      return;
    }
    setExpandedScheduleId(scheduleId);
    try {
      const res = await api.listScheduleRuns(activeLedger.id, scheduleId);
      setRunsBySchedule((prev) => ({ ...prev, [scheduleId]: res.runs || [] }));
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to load run history');
    }
  };

  const handleStopSchedule = async (scheduleId: string) => {
    setBusyScheduleId(scheduleId);
    try {
      const res = await api.stopSchedule(activeLedger.id, scheduleId);
      setSchedules((prev) => prev.map((s) => (s.id === scheduleId ? res.schedule : s)));
      onNotify(`Paused "${res.schedule.name}".`);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to pause schedule');
    } finally {
      setBusyScheduleId('');
    }
  };

  const handleDeleteSchedule = async (scheduleId: string) => {
    setBusyScheduleId(scheduleId);
    try {
      await api.deleteSchedule(activeLedger.id, scheduleId);
      setSchedules((prev) => prev.filter((s) => s.id !== scheduleId));
      onNotify('Schedule deleted.');
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to delete schedule');
    } finally {
      setBusyScheduleId('');
    }
  };

  const activeConnCount = connections.filter((c) => c.status === 'connected').length;

  return (
    <div className="space-y-5 min-w-0">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white flex items-center gap-2">
            <Bot className="w-5 h-5 text-emerald-600 dark:text-emerald-400" />
            <span>AI Agent</span>
          </h1>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            Tool-calling financial assistant across &ldquo;{activeLedger.name}&rdquo; and connected services.
          </p>
        </div>

        <button
          onClick={onOpenConnections}
          className="inline-flex items-center justify-center gap-1.5 px-3.5 py-2 rounded-xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-200 text-xs font-semibold transition cursor-pointer"
        >
          <Plug className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
          <span>Connections ({activeConnCount})</span>
        </button>
      </div>

      {/* Missing BYOK AI Config Notice */}
      {hasAIConfig === false && (
        <div className="rounded-2xl bg-amber-50 dark:bg-amber-950/50 border border-amber-200 dark:border-amber-800 p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="flex items-start gap-2.5 text-xs text-amber-900 dark:text-amber-200">
            <AlertCircle className="w-4 h-4 shrink-0 mt-0.5" />
            <div>
              <span className="font-bold">BYOK AI provider not configured.</span> Add your OpenAI, Gemini, Anthropic, or Ollama API key in Settings to run the AI Agent.
            </div>
          </div>
          <button
            onClick={onOpenSettings}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-amber-600 hover:bg-amber-700 text-white text-xs font-semibold shrink-0 cursor-pointer"
          >
            <Settings className="w-3.5 h-3.5" />
            <span>Configure in Settings</span>
          </button>
        </div>
      )}

      {/* Tab Switcher */}
      <div className="flex flex-wrap gap-1.5 p-1.5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800">
        <button
          onClick={() => setTab('chat')}
          className={`flex-1 min-w-[100px] py-2 px-3 rounded-xl text-xs font-semibold transition cursor-pointer ${
            tab === 'chat'
              ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900 shadow-xs'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          }`}
        >
          Chat
        </button>
        <button
          onClick={() => {
            setTab('review');
            loadStaged(stagedFilter);
          }}
          className={`flex-1 min-w-[120px] py-2 px-3 rounded-xl text-xs font-semibold transition inline-flex items-center justify-center gap-1.5 cursor-pointer ${
            tab === 'review'
              ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900 shadow-xs'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          }`}
        >
          <span>Pending Review</span>
          {pendingCount > 0 && (
            <span className="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-emerald-700 text-white">
              {pendingCount}
            </span>
          )}
        </button>
        <button
          onClick={() => {
            setTab('schedules');
            loadMeta();
          }}
          className={`flex-1 min-w-[130px] py-2 px-3 rounded-xl text-xs font-semibold transition inline-flex items-center justify-center gap-1.5 cursor-pointer ${
            tab === 'schedules'
              ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900 shadow-xs'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          }`}
        >
          <span>Running Schedules</span>
          {schedules.length > 0 && (
            <span className="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-slate-200 dark:bg-slate-700 text-slate-700 dark:text-slate-200">
              {schedules.length}
            </span>
          )}
        </button>
      </div>

      {/* TAB 1: CHAT */}
      {tab === 'chat' && (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-4 sm:p-5 space-y-4 min-w-0 overflow-hidden">
          {/* Top Bar: Conversations + Mode */}
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5 pb-3 border-b border-slate-100 dark:border-slate-800 min-w-0">
            <div className="flex items-center gap-2 min-w-0 w-full sm:flex-1 sm:max-w-sm">
              <select
                value={activeConvId}
                onChange={(e) => selectConversation(e.target.value)}
                className="flex-1 min-w-0 w-full truncate rounded-xl px-3 py-2 text-xs bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="">New Conversation</option>
                {conversations.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.title}
                  </option>
                ))}
              </select>
              <button
                type="button"
                onClick={() => selectConversation('')}
                title="Start new conversation"
                className="shrink-0 p-2 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 cursor-pointer"
              >
                <Plus className="w-3.5 h-3.5" />
              </button>
              {activeConvId && canEdit && (
                <button
                  type="button"
                  onClick={handleDeleteConversation}
                  title="Delete conversation"
                  className="shrink-0 p-2 rounded-xl bg-rose-50 dark:bg-rose-950/60 hover:bg-rose-100 dark:hover:bg-rose-950 text-rose-600 dark:text-rose-400 cursor-pointer"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              )}
            </div>

            <div className="flex items-center justify-between sm:justify-end gap-2 text-xs min-w-0 shrink-0">
              <span className="text-slate-500 dark:text-slate-400 font-medium shrink-0">Import Mode:</span>
              <select
                value={mode}
                onChange={(e) => setMode(e.target.value as 'review_queue' | 'auto_post')}
                className="min-w-0 rounded-xl px-2.5 py-1.5 text-xs font-semibold bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="review_queue">Review Queue (Safe)</option>
                <option value="auto_post">Auto-Post to Ledger</option>
              </select>
            </div>
          </div>

          {/* Starter Chips */}
          {messages.length === 0 && (
            <div className="py-4 space-y-3">
              <div className="text-xs font-semibold text-slate-500 dark:text-slate-400">Quick Actions</div>
              <div className="flex flex-wrap gap-2">
                {STARTER_PROMPTS.map((p) => (
                  <button
                    key={p}
                    type="button"
                    disabled={!canEdit || sending}
                    onClick={() => handleSend(p)}
                    className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-emerald-50 dark:hover:bg-emerald-950/50 hover:text-emerald-800 dark:hover:text-emerald-300 border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-200 transition cursor-pointer disabled:opacity-50"
                  >
                    <Sparkles className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
                    <span>{p}</span>
                  </button>
                ))}
              </div>
            </div>
          )}

          {/* Messages */}
          <div className="space-y-4 max-h-[60vh] overflow-y-auto pr-1">
            {messages.map((m) => {
              const isUser = m.role === 'user';
              const steps = (m.tool_steps || []) as AgentToolStep[];
              const stepsOpen = Boolean(expandedSteps[m.id]);
              const isCopied = copiedMsgId === m.id;
              return (
                <div key={m.id} className={`flex flex-col ${isUser ? 'items-end' : 'items-start'} space-y-1.5 min-w-0`}>
                  {!isUser && steps.length > 0 && (
                    <div className="w-full max-w-2xl">
                      <button
                        type="button"
                        onClick={() => setExpandedSteps((prev) => ({ ...prev, [m.id]: !stepsOpen }))}
                        className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-[11px] font-semibold text-slate-600 dark:text-slate-300 cursor-pointer"
                      >
                        <Wrench className="w-3 h-3 text-emerald-600 dark:text-emerald-400" />
                        <span>{steps.length} tool call{steps.length === 1 ? '' : 's'}</span>
                        {stepsOpen ? <ChevronUp className="w-3 h-3" /> : <ChevronDown className="w-3 h-3" />}
                      </button>
                      {stepsOpen && (
                        <div className="mt-1.5 space-y-1.5 rounded-2xl bg-slate-50 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 p-3 text-[11px]">
                          {steps.map((st, idx) => (
                            <div key={`${m.id}-st-${idx}`} className="border-b last:border-b-0 border-slate-200 dark:border-slate-700 pb-1.5 last:pb-0">
                              <div className="flex items-center justify-between gap-2 font-semibold text-slate-800 dark:text-slate-100">
                                <span>
                                  #{st.step} {st.name}
                                </span>
                                <span className="text-[10px] text-slate-400">{st.duration_ms}ms</span>
                              </div>
                              <div className="text-slate-500 dark:text-slate-400 font-mono truncate">{st.arguments}</div>
                              {!st.error && st.result && (
                                <div className="text-slate-600 dark:text-slate-300 font-mono truncate mt-0.5">
                                  {st.result.length > 240 ? `${st.result.slice(0, 240)}...` : st.result}
                                </div>
                              )}
                              {st.error && <div className="text-rose-600 dark:text-rose-400">{st.error}</div>}
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  )}
                  {isUser ? (
                    <div className="max-w-[85%] sm:max-w-xl rounded-2xl px-4 py-2.5 text-sm whitespace-pre-wrap break-words leading-relaxed bg-emerald-700 text-white">
                      {m.content}
                    </div>
                  ) : (
                    <div className="w-full sm:w-auto max-w-full sm:max-w-2xl min-w-0 space-y-1">
                      <div className="rounded-2xl px-4 py-3 bg-slate-100 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200/70 dark:border-slate-700 min-w-0 overflow-hidden">
                        <ChatMarkdown content={m.content} />
                      </div>
                      <div className="flex items-center gap-2 pl-1">
                        <button
                          type="button"
                          onClick={() => handleCopyMessage(m.id, m.content)}
                          aria-label={isCopied ? 'Copied response' : 'Copy response'}
                          className="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] font-medium text-slate-500 dark:text-slate-400 hover:text-slate-800 dark:hover:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 transition cursor-pointer"
                        >
                          {isCopied ? (
                            <>
                              <Check className="w-3 h-3 text-emerald-600 dark:text-emerald-400" />
                              <span className="text-emerald-700 dark:text-emerald-400">Copied</span>
                            </>
                          ) : (
                            <>
                              <Copy className="w-3 h-3" />
                              <span>Copy</span>
                            </>
                          )}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              );
            })}
            {sending && (
              <div className="inline-flex items-center gap-2 px-3.5 py-2 rounded-2xl bg-slate-100 dark:bg-slate-800 text-xs text-slate-500 dark:text-slate-400 animate-pulse">
                <Bot className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
                <span>Agent is thinking and calling tools...</span>
              </div>
            )}
            <div ref={messagesEndRef} />
          </div>

          {lastStagedBanner > 0 && (
            <div className="rounded-2xl bg-emerald-50 dark:bg-emerald-950/50 border border-emerald-200 dark:border-emerald-800 p-3 flex items-center justify-between gap-2 text-xs">
              <span className="font-semibold text-emerald-900 dark:text-emerald-200">
                Staged {lastStagedBanner} transaction(s) to Pending Review.
              </span>
              <button
                onClick={() => setTab('review')}
                className="px-3 py-1.5 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer"
              >
                Review Now
              </button>
            </div>
          )}

          {chatError && (
            <div className="rounded-xl bg-rose-50 dark:bg-rose-950/60 border border-rose-200 dark:border-rose-800 px-3 py-2 text-xs text-rose-700 dark:text-rose-300">
              {chatError}
            </div>
          )}

          {/* Composer */}
          <form
            onSubmit={(e) => {
              e.preventDefault();
              handleSend();
            }}
            className="flex items-center gap-2 pt-2 border-t border-slate-100 dark:border-slate-800 min-w-0"
          >
            <input
              type="text"
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              disabled={!canEdit || sending}
              placeholder={canEdit ? 'Ask the AI Agent to scrape Gmail, audit spending, or create a schedule...' : 'Viewer role cannot send chat actions'}
              className="flex-1 min-w-0 rounded-xl px-3.5 py-2.5 text-xs sm:text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
            <button
              type="submit"
              disabled={!canEdit || sending || !draft.trim()}
              className="shrink-0 inline-flex items-center gap-1.5 px-4 py-2.5 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold transition cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
            >
              <Send className="w-3.5 h-3.5" />
              <span>Send</span>
            </button>
          </form>
        </div>
      )}

      {/* TAB 2: PENDING REVIEW INBOX */}
      {tab === 'review' && (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              {(['pending', 'approved', 'rejected', 'all'] as const).map((st) => (
                <button
                  key={st}
                  onClick={() => setStagedFilter(st)}
                  className={`px-3 py-1.5 rounded-xl text-xs font-semibold capitalize transition cursor-pointer ${
                    stagedFilter === st
                      ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900'
                      : 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 hover:bg-slate-200 dark:hover:bg-slate-700'
                  }`}
                >
                  {st}
                </button>
              ))}
            </div>

            {canEdit && pendingCount > 0 && stagedFilter === 'pending' && (
              <button
                onClick={handleApproveAll}
                disabled={approvingAll}
                className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold transition cursor-pointer disabled:opacity-60"
              >
                <CheckCheck className="w-3.5 h-3.5" />
                <span>{approvingAll ? 'Approving...' : `Approve All (${pendingCount})`}</span>
              </button>
            )}
          </div>

          {stagedEntries.length === 0 ? (
            <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 border border-dashed border-slate-200 dark:border-slate-700 p-6 text-center space-y-1">
              <div className="text-xs font-semibold text-slate-700 dark:text-slate-200">
                No {stagedFilter === 'all' ? '' : stagedFilter} staged transactions
              </div>
              <p className="text-xs text-slate-500 dark:text-slate-400">
                Ask the AI Agent in Chat to scrape Gmail or stage transactions for review.
              </p>
            </div>
          ) : (
            <div className="space-y-3">
              {stagedEntries.map((item) => (
                <div
                  key={item.id}
                  className="rounded-2xl bg-slate-50 dark:bg-slate-800/70 border border-slate-200 dark:border-slate-700 p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
                >
                  <div className="space-y-1 min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold text-slate-900 dark:text-white truncate">{item.merchant}</span>
                      <span className="text-[10px] font-bold uppercase px-2 py-0.5 rounded-full bg-slate-200 dark:bg-slate-700 text-slate-700 dark:text-slate-200">
                        {item.ux_action}
                      </span>
                      <span className="text-[11px] font-semibold text-slate-500 dark:text-slate-400 tabular-nums">
                        {item.tx_date}
                      </span>
                      {item.status !== 'pending' && (
                        <span
                          className={`text-[10px] font-bold uppercase px-2 py-0.5 rounded-full ${
                            item.status === 'approved'
                              ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300'
                              : 'bg-rose-100 text-rose-800 dark:bg-rose-950/70 dark:text-rose-300'
                          }`}
                        >
                          {item.status}
                        </span>
                      )}
                    </div>
                    <div className="text-xs text-slate-600 dark:text-slate-300">
                      {item.from_account_name} -&gt; {item.to_account_name}
                    </div>
                    <div className="text-[11px] text-slate-400 dark:text-slate-500 font-mono truncate">
                      {item.idempotency_key}
                    </div>
                  </div>

                  <div className="flex items-center justify-between sm:justify-end gap-3 shrink-0">
                    <div className="text-sm font-extrabold tabular-nums text-slate-900 dark:text-white">
                      {formatMinor(item.amount_minor, item.currency)}
                    </div>
                    {canEdit && item.status === 'pending' && (
                      <div className="flex items-center gap-1.5">
                        <button
                          onClick={() => handleApproveOne(item.id)}
                          disabled={busyStagedId === item.id}
                          className="inline-flex items-center gap-1 px-3 py-1.5 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
                        >
                          <Check className="w-3.5 h-3.5" />
                          <span>Approve</span>
                        </button>
                        <button
                          onClick={() => handleRejectOne(item.id)}
                          disabled={busyStagedId === item.id}
                          className="inline-flex items-center gap-1 px-3 py-1.5 rounded-xl bg-rose-50 dark:bg-rose-950/60 hover:bg-rose-100 dark:hover:bg-rose-950 text-rose-700 dark:text-rose-300 text-xs font-semibold cursor-pointer disabled:opacity-50"
                        >
                          <X className="w-3.5 h-3.5" />
                          <span>Reject</span>
                        </button>
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* TAB 3: RUNNING SCHEDULES (Read, Stop/Pause, Delete ONLY) */}
      {tab === 'schedules' && (
        <div className="space-y-4">
          <div className="rounded-2xl bg-sky-50 dark:bg-sky-950/50 border border-sky-200 dark:border-sky-800 px-4 py-3 text-xs text-sky-900 dark:text-sky-200">
            Schedules are created and edited exclusively by the AI Agent. Ask the Agent in Chat to add, edit, or resume a schedule.
          </div>

          {schedules.length === 0 ? (
            <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-6 text-center space-y-1">
              <div className="text-xs font-semibold text-slate-700 dark:text-slate-200">No schedules configured yet</div>
              <p className="text-xs text-slate-500 dark:text-slate-400">
                Try asking the AI Agent: &ldquo;Create a daily schedule at 08:00 WIB to scrape new Gmail bank alerts.&rdquo;
              </p>
            </div>
          ) : (
            <div className="space-y-3">
              {schedules.map((sc) => {
                const expanded = expandedScheduleId === sc.id;
                const runs = runsBySchedule[sc.id] || [];
                const modeLabel = (sc.config?.mode as string) || 'review_queue';
                return (
                  <div
                    key={sc.id}
                    className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-4 sm:p-5 space-y-3"
                  >
                    <div className="flex flex-col sm:flex-row sm:items-start justify-between gap-3">
                      <div className="space-y-1 min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="text-sm font-bold text-slate-900 dark:text-white">{sc.name}</span>
                          <span className={`text-[10px] font-bold uppercase px-2 py-0.5 rounded-full ${scheduleStatusTone(sc.status)}`}>
                            {sc.status}
                          </span>
                          <code className="text-[11px] px-2 py-0.5 rounded-lg bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-200">
                            {sc.cron_expr} ({sc.timezone})
                          </code>
                          <span className="text-[10px] font-semibold uppercase px-2 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300">
                            {modeLabel}
                          </span>
                        </div>
                        {sc.description && <p className="text-xs text-slate-600 dark:text-slate-300">{sc.description}</p>}
                        <div className="flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-slate-500 dark:text-slate-400">
                          <span className="inline-flex items-center gap-1">
                            <Clock className="w-3 h-3" />
                            Next run: {formatShortDateTime(sc.next_run_at)}
                          </span>
                          <span>Last watermark: {formatShortDateTime(sc.last_cursor_at)}</span>
                        </div>
                      </div>

                      <div className="flex items-center gap-2 shrink-0">
                        <button
                          onClick={() => handleToggleScheduleRuns(sc.id)}
                          className="inline-flex items-center gap-1 px-3 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold cursor-pointer"
                        >
                          <span>Runs</span>
                          {expanded ? <ChevronUp className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
                        </button>
                        {canEdit && sc.status === 'active' && (
                          <button
                            onClick={() => handleStopSchedule(sc.id)}
                            disabled={busyScheduleId === sc.id}
                            className="inline-flex items-center gap-1 px-3 py-1.5 rounded-xl bg-amber-50 dark:bg-amber-950/60 hover:bg-amber-100 dark:hover:bg-amber-950 text-amber-800 dark:text-amber-300 text-xs font-semibold cursor-pointer disabled:opacity-50"
                          >
                            <PauseCircle className="w-3.5 h-3.5" />
                            <span>Stop</span>
                          </button>
                        )}
                        {canEdit && (
                          <button
                            onClick={() => handleDeleteSchedule(sc.id)}
                            disabled={busyScheduleId === sc.id}
                            className="inline-flex items-center gap-1 px-3 py-1.5 rounded-xl bg-rose-50 dark:bg-rose-950/60 hover:bg-rose-100 dark:hover:bg-rose-950 text-rose-700 dark:text-rose-300 text-xs font-semibold cursor-pointer disabled:opacity-50"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                            <span>Delete</span>
                          </button>
                        )}
                      </div>
                    </div>

                    {expanded && (
                      <div className="pt-3 border-t border-slate-100 dark:border-slate-800 space-y-2">
                        <div className="text-[11px] font-semibold text-slate-500 dark:text-slate-400">
                          Prompt Template: <span className="font-normal text-slate-700 dark:text-slate-300">{sc.prompt_template}</span>
                        </div>
                        {runs.length === 0 ? (
                          <div className="text-xs text-slate-500 dark:text-slate-400">No runs recorded yet.</div>
                        ) : (
                          <div className="space-y-2">
                            {runs.map((run) => (
                              <div
                                key={run.id}
                                className="rounded-2xl bg-slate-50 dark:bg-slate-800/70 border border-slate-200 dark:border-slate-700 p-3 text-xs space-y-1"
                              >
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                  <div className="flex items-center gap-2">
                                    <span
                                      className={`text-[10px] font-bold uppercase px-2 py-0.5 rounded-full ${
                                        run.status === 'success'
                                          ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300'
                                          : run.status === 'failed'
                                            ? 'bg-rose-100 text-rose-800 dark:bg-rose-950/70 dark:text-rose-300'
                                            : 'bg-sky-100 text-sky-800 dark:bg-sky-950/70 dark:text-sky-300'
                                      }`}
                                    >
                                      {run.status}
                                    </span>
                                    <span className="text-[11px] text-slate-500 dark:text-slate-400">
                                      Window: {formatWindowLabel(run.cursor_from, run.cursor_to)}
                                    </span>
                                  </div>
                                  <span className="text-[11px] text-slate-500 dark:text-slate-400">
                                    Created: {run.entries_created} | Staged: {run.entries_staged} | Tools: {run.tool_calls_count}
                                  </span>
                                </div>
                                {run.summary && (
                                  <div className="pt-1">
                                    <ChatMarkdown content={run.summary} compact />
                                  </div>
                                )}
                                {run.error_message && <div className="text-rose-600 dark:text-rose-400">{run.error_message}</div>}
                              </div>
                            ))}
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
