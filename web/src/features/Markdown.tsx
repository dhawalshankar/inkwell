import { Fragment, type ReactNode } from "react";
import { Link } from "react-router";
import { cn } from "../lib/cn";

// A small Markdown subset for pages and news posts: headings, paragraphs, lists,
// quotes, rules, and inline bold, italics, code and links. It builds React
// elements and never HTML strings, so no text can inject markup; links go only
// to our own paths, https, http and mailto.

export type Block =
  | { kind: "heading"; level: 2 | 3 | 4; text: string }
  | { kind: "paragraph"; lines: string[] }
  | { kind: "list"; ordered: boolean; items: string[] }
  | { kind: "quote"; blocks: Block[] }
  | { kind: "rule" };

const heading = /^(#{1,6})\s+(.*?)\s*#*\s*$/;
const rule = /^(?:-{3,}|\*{3,}|_{3,})\s*$/;
const bullet = /^\s{0,3}[-*+]\s+(.*)$/;
const numbered = /^\s{0,3}\d{1,9}[.)]\s+(.*)$/;
const quote = /^\s{0,3}>\s?(.*)$/;

function startsBlock(line: string) {
  return heading.test(line) || rule.test(line) || bullet.test(line) || numbered.test(line) || quote.test(line);
}

export function parseMarkdown(source: string): Block[] {
  const lines = source.replace(/\r\n?/g, "\n").split("\n");
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (line.trim() === "") {
      i++;
      continue;
    }
    let m: RegExpMatchArray | null;
    if ((m = line.match(heading))) {
      // The page title is the h1, so "#" and "##" are both section headings.
      blocks.push({ kind: "heading", level: Math.min(Math.max(m[1].length, 2), 4) as 2 | 3 | 4, text: m[2] });
      i++;
    } else if (rule.test(line)) {
      blocks.push({ kind: "rule" });
      i++;
    } else if (quote.test(line)) {
      const inner: string[] = [];
      while (i < lines.length && (m = lines[i].match(quote))) {
        inner.push(m[1]);
        i++;
      }
      blocks.push({ kind: "quote", blocks: parseMarkdown(inner.join("\n")) });
    } else if (bullet.test(line) || numbered.test(line)) {
      const ordered = !bullet.test(line);
      const marker = ordered ? numbered : bullet;
      const items: string[] = [];
      while (i < lines.length) {
        const l = lines[i];
        if ((m = l.match(marker))) items.push(m[1]);
        else if (l.trim() !== "" && /^\s+/.test(l) && items.length) items[items.length - 1] += " " + l.trim();
        else break;
        i++;
      }
      blocks.push({ kind: "list", ordered, items });
    } else {
      const para: string[] = [];
      while (i < lines.length && lines[i].trim() !== "" && (para.length === 0 || !startsBlock(lines[i]))) {
        para.push(lines[i]);
        i++;
      }
      blocks.push({ kind: "paragraph", lines: para });
    }
  }
  return blocks;
}

// safeHref is the link target if it is one of ours or https/http/mailto, else null.
export function safeHref(href: string): { internal: boolean; href: string } | null {
  const h = href.trim();
  if (h.startsWith("/") && !h.startsWith("//") && !h.startsWith("/\\")) return { internal: true, href: h };
  if (h.startsWith("#")) return { internal: false, href: h };
  if (/^(https?:\/\/|mailto:)[^\s]+$/i.test(h)) return { internal: false, href: h };
  return null;
}

const inlineToken = /\\([\\`*_[\]()#+\-.!>])|`([^`]+)`|\*\*(.+?)\*\*|__(.+?)__|\*(.+?)\*|\b_(.+?)_\b|\[([^\]]+)\]\(([^)\s]+)\)/g;

export function renderInline(text: string, key = ""): ReactNode[] {
  const out: ReactNode[] = [];
  let last = 0;
  let n = 0;
  for (const m of text.matchAll(inlineToken)) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const k = `${key}${n++}`;
    const [, escaped, code, strong1, strong2, em1, em2, label, href] = m;
    if (escaped !== undefined) out.push(escaped);
    else if (code !== undefined) out.push(<code key={k} className="rounded bg-surface-2 px-1 py-0.5 text-[0.9em]">{code}</code>);
    else if (strong1 !== undefined || strong2 !== undefined)
      out.push(<strong key={k}>{renderInline(strong1 ?? strong2, `${k}-`)}</strong>);
    else if (em1 !== undefined || em2 !== undefined) out.push(<em key={k}>{renderInline(em1 ?? em2, `${k}-`)}</em>);
    else {
      const target = safeHref(href);
      const children = renderInline(label, `${k}-`);
      if (!target) out.push(<Fragment key={k}>{children}</Fragment>);
      else if (target.internal)
        out.push(
          <Link key={k} to={target.href}>
            {children}
          </Link>,
        );
      else
        out.push(
          <a key={k} href={target.href} rel="noopener noreferrer">
            {children}
          </a>,
        );
    }
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

function Paragraph({ lines }: { lines: string[] }) {
  // A line ending in two spaces or a backslash breaks; others join with a space.
  return (
    <p>
      {lines.map((line, i) => {
        const hard = /( {2,}|\\)$/.test(line);
        const text = line.replace(/( {2,}|\\)$/, "").trim();
        return (
          <Fragment key={i}>
            {renderInline(text, `${i}-`)}
            {i < lines.length - 1 && (hard ? <br /> : " ")}
          </Fragment>
        );
      })}
    </p>
  );
}

const headingClass = { 2: "text-2xl", 3: "text-xl", 4: "text-lg" } as const;

function Blocks({ blocks }: { blocks: Block[] }) {
  return blocks.map((b, i) => {
    switch (b.kind) {
      case "heading": {
        const H = `h${b.level}` as const;
        return (
          <H key={i} className={cn(headingClass[b.level], "pt-2")}>
            {renderInline(b.text)}
          </H>
        );
      }
      case "paragraph":
        return <Paragraph key={i} lines={b.lines} />;
      case "list": {
        const L = b.ordered ? "ol" : "ul";
        return (
          <L key={i} className={cn("space-y-1.5 pl-6", b.ordered ? "list-decimal" : "list-disc")}>
            {b.items.map((item, j) => (
              <li key={j}>{renderInline(item)}</li>
            ))}
          </L>
        );
      }
      case "quote":
        return (
          <blockquote key={i} className="space-y-3 border-l-4 border-ink-sapphire-soft pl-4 text-muted italic">
            <Blocks blocks={b.blocks} />
          </blockquote>
        );
      case "rule":
        return <hr key={i} className="border-border" />;
    }
  });
}

export function Markdown({ source, className }: { source: string; className?: string }) {
  return (
    <div className={cn("space-y-4 leading-relaxed", className)}>
      <Blocks blocks={parseMarkdown(source)} />
    </div>
  );
}
