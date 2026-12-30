import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, it, expect } from 'vitest';
import { ChatMarkdown, sanitizeMarkdownUrl } from './ChatMarkdown';

describe('sanitizeMarkdownUrl', () => {
  it('allows http, https, and mailto URLs', () => {
    expect(sanitizeMarkdownUrl('https://getfinance.powerup.id')).toBe('https://getfinance.powerup.id');
    expect(sanitizeMarkdownUrl('http://localhost:8080/api')).toBe('http://localhost:8080/api');
    expect(sanitizeMarkdownUrl('mailto:support@example.com')).toBe('mailto:support@example.com');
  });

  it('rejects javascript:, data:, and empty URLs', () => {
    expect(sanitizeMarkdownUrl('javascript:alert(1)')).toBe('');
    expect(sanitizeMarkdownUrl('  JAVASCRIPT:alert(1)  ')).toBe('');
    expect(sanitizeMarkdownUrl('data:text/html,<script>alert(1)</script>')).toBe('');
    expect(sanitizeMarkdownUrl('')).toBe('');
  });
});

describe('ChatMarkdown', () => {
  it('renders headings, emphasis, and strikethrough', () => {
    const md = [
      '# Monthly Audit',
      '## Spending Summary',
      'Total spent: **Rp 2.450.000** (*under budget*) ~~Rp 3.000.000~~',
    ].join('\n\n');

    const html = renderToStaticMarkup(<ChatMarkdown content={md} />);
    expect(html).toContain('<h1');
    expect(html).toContain('Monthly Audit');
    expect(html).toContain('<h2');
    expect(html).toContain('<strong');
    expect(html).toContain('Rp 2.450.000');
    expect(html).toContain('<em');
    expect(html).toContain('<del');
  });

  it('renders bulleted, numbered, and nested lists', () => {
    const md = [
      '- Food: Rp 1.200.000',
      '  - Coffee: Rp 250.000',
      '- Transport: Rp 400.000',
      '',
      '1. Review staged entries',
      '2. Approve all',
    ].join('\n');

    const html = renderToStaticMarkup(<ChatMarkdown content={md} />);
    expect(html).toContain('<ul');
    expect(html).toContain('<ol');
    expect(html).toContain('Coffee: Rp 250.000');
    expect(html).toContain('Review staged entries');
  });

  it('renders GFM tables inside an overflow-x-auto wrapper with tabular-nums cells', () => {
    const md = [
      '| Date | Merchant | Amount |',
      '| --- | --- | ---: |',
      '| 2026-12-28 | Kopi Kenangan | Rp 45.000 |',
    ].join('\n');

    const html = renderToStaticMarkup(<ChatMarkdown content={md} />);
    expect(html).toContain('overflow-x-auto');
    expect(html).toContain('<table');
    expect(html).toContain('<thead');
    expect(html).toContain('<tbody');
    expect(html).toContain('tabular-nums');
    expect(html).toContain('Kopi Kenangan');
    expect(html).toContain('Rp 45.000');
  });

  it('renders inline code, fenced code blocks, blockquotes, and horizontal rules', () => {
    const md = [
      'Use `gmail:193a8b` as the idempotency key.',
      '',
      '```json',
      '{"mode": "review_queue"}',
      '```',
      '',
      '> Tip: Review staged entries before posting.',
      '',
      '---',
    ].join('\n');

    const html = renderToStaticMarkup(<ChatMarkdown content={md} />);
    expect(html).toContain('<code');
    expect(html).toContain('gmail:193a8b');
    expect(html).toContain('<pre');
    expect(html).toContain('{&quot;mode&quot;: &quot;review_queue&quot;}');
    expect(html).toContain('<blockquote');
    expect(html).toContain('<hr');
  });

  it('opens safe external links in a new tab and neutralizes unsafe links', () => {
    const md = [
      'Read [docs](https://example.com/docs).',
      'Do not click [bad](javascript:alert(1)).',
    ].join('\n\n');

    const html = renderToStaticMarkup(<ChatMarkdown content={md} />);
    expect(html).toContain('href="https://example.com/docs"');
    expect(html).toContain('target="_blank"');
    expect(html).toContain('rel="noopener noreferrer"');
    expect(html).not.toContain('javascript:');
    expect(html).toContain('>bad</span>');
  });

  it('escapes raw HTML tags instead of rendering live DOM nodes', () => {
    const md = 'Hello <script>alert("xss")</script> <img src=x onerror=alert(1) />';
    const html = renderToStaticMarkup(<ChatMarkdown content={md} />);
    expect(html).not.toContain('<script>');
    expect(html).not.toContain('<img');
    expect(html).toContain('&lt;script&gt;');
  });

  it('supports compact typography variant', () => {
    const html = renderToStaticMarkup(<ChatMarkdown content="Staged **3** entries." compact />);
    expect(html).toContain('text-xs');
    expect(html).toContain('3');
  });
});
