// A small reader for the Markdown a model writes: paragraphs, headings,
// lists, quotes, rules, tables, code blocks, and inside a line code, bold,
// italic, struck text and links. It builds React elements and never sets
// HTML from text, so nothing a model writes can become markup or script.
// Decision 0150 says why this is written here and not taken from a package.

import { announce } from "./announce";
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { Icon } from "./Icon";
import { Cite } from "./citations";
import { foldSources } from "./foldSources";
import { SourcesFold } from "./SourcesFold";
import { parse, type Block } from "./markdownBlocks";

// Inside a line. One pattern, tried left to right:
// 1 an escaped mark, 2-3 code, 4-5 a link, 6 bold, 7 bold with underscores,
// 8 italic, 9 italic with underscores, 10 struck, 11 a bare address.
const inlinePattern =
  /\\([\\`*_~[\]()#>!.+-])|(`+)(?!`)([\s\S]*?[^`])\2(?!`)|\[([^\]\n]+)\]\(\s*([^()\s]+(?:\([^()\s]*\)[^()\s]*)*)(?:\s+"[^"]*")?\s*\)|\*\*(?=\S)([\s\S]*?\S)\*\*|(?<![A-Za-z0-9])__(?=\S)([\s\S]*?\S)__(?![A-Za-z0-9])|\*(?=[^\s*])([\s\S]*?[^\s*])\*(?!\*)|(?<![A-Za-z0-9_])_(?=[^\s_])([\s\S]*?[^\s_])_(?![A-Za-z0-9_])|~~(?=\S)([\s\S]*?\S)~~|(https?:\/\/[^\s<>"'`]*[^\s<>"'`.,;:!?)\]}])/g;

// 12 a citation, [n], which links to its source when the reply's web steps
// read one with that number (citations.tsx), and is plain text otherwise.
const withCitations = new RegExp(inlinePattern.source + String.raw`|\[(\d{1,4})\](?!\()`, "g");

/** An address a reply may link to. Anything else is shown as plain text. */
function safeAddress(href: string): boolean {
  return /^(https?:\/\/|mailto:)/i.test(href);
}

function inline(text: string, keyBase = ""): ReactNode[] {
  const out: ReactNode[] = [];
  const pattern = new RegExp(withCitations.source, "g");
  let last = 0;
  let n = 0;
  for (let m = pattern.exec(text); m; m = pattern.exec(text)) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const key = keyBase + "i" + n++;
    if (m[1] !== undefined) out.push(m[1]);
    else if (m[3] !== undefined) out.push(<code key={key}>{m[3].replace(/^ (.*) $/s, "$1")}</code>);
    else if (m[4] !== undefined) {
      if (safeAddress(m[5])) {
        out.push(
          <a key={key} href={m[5]} target="_blank" rel="noopener noreferrer">
            {inline(m[4], key)}
          </a>,
        );
      } else out.push(m[0]);
    } else if (m[6] !== undefined || m[7] !== undefined) out.push(<strong key={key}>{inline(m[6] ?? m[7], key)}</strong>);
    else if (m[8] !== undefined || m[9] !== undefined) out.push(<em key={key}>{inline(m[8] ?? m[9], key)}</em>);
    else if (m[10] !== undefined) out.push(<del key={key}>{inline(m[10], key)}</del>);
    else if (m[11] !== undefined) {
      out.push(
        <a key={key} href={m[11]} target="_blank" rel="noopener noreferrer">
          {m[11]}
        </a>,
      );
    } else if (m[12] !== undefined) out.push(<Cite key={key} n={Number(m[12])} raw={m[0]} />);
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

async function copyText(text: string): Promise<boolean> {
  try {
    // The clipboard is offered only on localhost and over HTTPS.
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall through to the older way.
  }
  const area = document.createElement("textarea");
  area.value = text;
  area.setAttribute("readonly", "");
  area.className = "offscreen";
  document.body.appendChild(area);
  area.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  area.remove();
  return ok;
}

/** A button that copies text and says so for a moment. */
export function CopyButton({ text, label = "Copy" }: { text: string; label?: string }) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  async function copy() {
    const ok = await copyText(text);
    setState(ok ? "copied" : "failed");
    announce(ok ? "Copied" : "Could not copy"); // the hidden status line (announce.ts), not the button
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setState("idle"), 1600);
  }
  const said = state === "copied" ? "Copied" : state === "failed" ? "Could not copy" : label;
  // The words are a span of their own: on a phone, under a message, only the
  // icon shows and the words are for a screen reader (P10-07).
  return (
    <button type="button" className="copy-button" onClick={copy} aria-label={said} title={said}>
      <Icon name={state === "copied" ? "check" : "copy"} size={14} />
      <span className="action-label">{said}</span>
    </button>
  );
}

export function CodeBlock({ lang, text }: { lang: string; text: string }) {
  return (
    <div className="code-block">
      <div className="code-head">
        <span className="code-lang">{lang || "code"}</span>
        <CopyButton text={text} />
      </div>
      <pre>
        <code>{text}</code>
      </pre>
    </div>
  );
}

/** A fenced block as it was read: its language, its text, and whether its closing fence was found. */
export type FencedBlock = { lang: string; text: string; closed: boolean };

/**
 * What may draw a fenced block as something other than a code block (P9-04):
 * it returns what to draw, or undefined for the code block. Only the
 * conversation gives one (InlineVisuals.tsx). Everywhere else a reply's text is
 * shown, on a shared page above all, there is none, and every fenced block
 * is a code block.
 */
export const FenceDrawer = createContext<((block: FencedBlock) => ReactNode | undefined) | undefined>(undefined);

function Fence({ lang, text, closed }: FencedBlock) {
  const draw = useContext(FenceDrawer);
  return draw?.({ lang, text, closed }) ?? <CodeBlock lang={lang} text={text} />;
}

function render(blocks: Block[], keyBase: string): ReactNode[] {
  return blocks.map((b, i) => {
    const key = keyBase + i;
    switch (b.kind) {
      case "p":
        return <p key={key}>{inline(b.text)}</p>;
      case "h": {
        // A reply's headings sit under the page's own, so they start at h2.
        const level = Math.min(b.level + 1, 6);
        const Tag = `h${level}` as "h2" | "h3" | "h4" | "h5" | "h6";
        return (
          <Tag key={key} className={"md-h md-h" + b.level}>
            {inline(b.text)}
          </Tag>
        );
      }
      case "code":
        return <Fence key={key} lang={b.lang} text={b.text} closed={b.closed} />;
      case "rule":
        return <hr key={key} />;
      case "quote":
        return <blockquote key={key}>{render(parse(b.text), key + "q")}</blockquote>;
      case "list": {
        const items = b.items.map((item, n) => {
          const inner = parse(item);
          const only = inner.length === 1 && inner[0].kind === "p" ? inner[0] : undefined;
          return <li key={n}>{only ? inline(only.text) : render(inner, key + "l" + n)}</li>;
        });
        return b.ordered ? (
          <ol key={key} start={b.start}>
            {items}
          </ol>
        ) : (
          <ul key={key}>{items}</ul>
        );
      }
      case "table":
        return (
          <div key={key} className="table-wrap">
            <table>
              <thead>
                <tr>
                  {b.head.map((c, n) => (
                    <th key={n}>{inline(c)}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {b.rows.map((row, r) => (
                  <tr key={r}>
                    {b.head.map((_, n) => (
                      <td key={n}>{inline(row[n] ?? "")}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        );
    }
  });
}

/** A model's text, shown as it reads. Safe to call again as the text grows. */
// A list of sources in the text (foldSources.ts) is folded, closed until the
// person opens it; what comes after it stays where it was.
export function Markdown({ text }: { text: string }) {
  const fold = foldSources(text);
  if (!fold) return <div className="md">{render(parse(text), "b")}</div>;
  return (
    <div className="md">
      {fold.before !== "" && render(parse(fold.before), "b")}
      <SourcesFold count={fold.count}>{render(parse(fold.list), "s")}</SourcesFold>
      {fold.after !== "" && render(parse(fold.after), "a")}
    </div>
  );
}
