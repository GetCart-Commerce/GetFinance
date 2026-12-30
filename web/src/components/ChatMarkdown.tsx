import React from 'react';
import Markdown, { type Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';

export interface ChatMarkdownProps {
  content: string;
  compact?: boolean;
}

const SAFE_URL_RE = /^(https?:|mailto:)/i;

/**
 * Only allow http(s) and mailto links in agent Markdown responses.
 * Returns an empty string for unsafe protocols (e.g. javascript:, data:).
 */
export function sanitizeMarkdownUrl(url: string): string {
  const trimmed = url.trim();
  if (!trimmed || !SAFE_URL_RE.test(trimmed)) {
    return '';
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:' || parsed.protocol === 'mailto:') {
      return trimmed;
    }
  } catch {
    return '';
  }
  return '';
}

const markdownComponents: Components = {
  h1: ({ children }) => (
    <h1 className="text-base font-bold text-slate-900 dark:text-white mt-3.5 mb-1.5 first:mt-0 tracking-tight">
      {children}
    </h1>
  ),
  h2: ({ children }) => (
    <h2 className="text-[15px] font-bold text-slate-900 dark:text-white mt-3 mb-1.5 first:mt-0 tracking-tight">
      {children}
    </h2>
  ),
  h3: ({ children }) => (
    <h3 className="text-sm font-bold text-slate-900 dark:text-white mt-2.5 mb-1 first:mt-0">
      {children}
    </h3>
  ),
  h4: ({ children }) => (
    <h4 className="text-xs font-bold uppercase tracking-wide text-slate-700 dark:text-slate-300 mt-2.5 mb-1 first:mt-0">
      {children}
    </h4>
  ),
  p: ({ children }) => (
    <p className="my-2 first:mt-0 last:mb-0 leading-relaxed break-words">
      {children}
    </p>
  ),
  strong: ({ children }) => (
    <strong className="font-semibold text-slate-900 dark:text-white">
      {children}
    </strong>
  ),
  em: ({ children }) => <em className="italic">{children}</em>,
  del: ({ children }) => (
    <del className="line-through text-slate-500 dark:text-slate-400">
      {children}
    </del>
  ),
  ul: ({ children }) => (
    <ul className="my-2 first:mt-0 last:mb-0 pl-5 list-disc space-y-1 [&>li>ul]:mt-1 [&>li>ol]:mt-1">
      {children}
    </ul>
  ),
  ol: ({ children }) => (
    <ol className="my-2 first:mt-0 last:mb-0 pl-5 list-decimal space-y-1 [&>li>ul]:mt-1 [&>li>ol]:mt-1">
      {children}
    </ol>
  ),
  li: ({ children }) => (
    <li className="leading-relaxed break-words [&>p]:my-1 [&>p:first-child]:mt-0 [&>p:last-child]:mb-0">
      {children}
    </li>
  ),
  blockquote: ({ children }) => (
    <blockquote className="my-2.5 pl-3 border-l-2 border-emerald-600/70 dark:border-emerald-400/70 text-slate-600 dark:text-slate-300 italic">
      {children}
    </blockquote>
  ),
  hr: () => <hr className="my-3 border-t border-slate-200 dark:border-slate-700" />,
  pre: ({ children }) => (
    <pre className="my-2.5 p-3 rounded-xl bg-slate-900 dark:bg-slate-950 text-slate-100 border border-slate-800 overflow-x-auto text-xs font-mono leading-relaxed [&_code]:bg-transparent [&_code]:p-0 [&_code]:text-inherit [&_code]:rounded-none [&_code]:text-xs [&_code]:break-normal">
      {children}
    </pre>
  ),
  code: ({ children, className }) => (
    <code
      className={`px-1.5 py-0.5 rounded-md bg-slate-200/80 dark:bg-slate-900/80 text-slate-800 dark:text-slate-200 font-mono text-[0.85em] break-words ${className ?? ''}`}
    >
      {children}
    </code>
  ),
  table: ({ children }) => (
    <div className="my-2.5 w-full overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-700 bg-white/80 dark:bg-slate-900/60">
      <table className="w-full border-collapse text-left text-xs">
        {children}
      </table>
    </div>
  ),
  thead: ({ children }) => (
    <thead className="bg-slate-200/70 dark:bg-slate-900/80 text-slate-700 dark:text-slate-200">
      {children}
    </thead>
  ),
  tbody: ({ children }) => (
    <tbody className="divide-y divide-slate-200/80 dark:divide-slate-700/80">
      {children}
    </tbody>
  ),
  tr: ({ children }) => (
    <tr className="transition-colors hover:bg-slate-50/80 dark:hover:bg-slate-800/60">
      {children}
    </tr>
  ),
  th: ({ children }) => (
    <th className="px-3 py-2 font-semibold whitespace-nowrap border-b border-slate-200 dark:border-slate-700">
      {children}
    </th>
  ),
  td: ({ children }) => (
    <td className="px-3 py-2 tabular-nums align-top text-slate-800 dark:text-slate-200">
      {children}
    </td>
  ),
  a: ({ href, children }) => {
    const safeHref = href ? sanitizeMarkdownUrl(href) : '';
    if (!safeHref) {
      return <span className="text-slate-700 dark:text-slate-300">{children}</span>;
    }
    return (
      <a
        href={safeHref}
        target="_blank"
        rel="noopener noreferrer"
        className="text-emerald-700 dark:text-emerald-400 underline underline-offset-2 hover:text-emerald-800 dark:hover:text-emerald-300 break-words"
      >
        {children}
      </a>
    );
  },
  input: ({ type, checked }) => {
    if (type !== 'checkbox') return null;
    return (
      <input
        type="checkbox"
        checked={Boolean(checked)}
        disabled
        readOnly
        className="mr-1.5 align-middle accent-emerald-700"
      />
    );
  },
};

export function ChatMarkdown({ content, compact = false }: ChatMarkdownProps) {
  return (
    <div className={`min-w-0 ${compact ? 'text-xs' : 'text-sm'} leading-relaxed text-slate-900 dark:text-slate-100`}>
      <Markdown
        remarkPlugins={[remarkGfm]}
        urlTransform={sanitizeMarkdownUrl}
        components={markdownComponents}
      >
        {content}
      </Markdown>
    </div>
  );
}
