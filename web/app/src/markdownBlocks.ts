// The block reader of Markdown.tsx: paragraphs, headings, lists, quotes,
// rules, tables and code blocks, as plain values, so it is tested without a
// page. Markdown.tsx draws them, and reads what is inside a line.

export type Block =
  | { kind: "p"; text: string }
  | { kind: "h"; level: number; text: string }
  | { kind: "code"; lang: string; text: string; closed: boolean }
  | { kind: "list"; ordered: boolean; start: number; items: string[] }
  | { kind: "quote"; text: string }
  | { kind: "rule" }
  | { kind: "table"; head: string[]; rows: string[][] };

const fence = /^ {0,3}(`{3,}|~{3,})\s*([^\s`]*)/;
const heading = /^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$/;
const rule = /^ {0,3}([-*_])(?:\s*\1){2,}\s*$/;
const bullet = /^( {0,3})([-*+])\s+(.*)$/;
const numbered = /^( {0,3})(\d{1,9})[.)]\s+(.*)$/;
const quote = /^ {0,3}>\s?(.*)$/;
const tableDivider = /^\s*\|?\s*:?-{1,}:?\s*(\|\s*:?-{1,}:?\s*)*\|?\s*$/;

function cells(line: string): string[] {
  let text = line.trim();
  if (text.startsWith("|")) text = text.slice(1);
  if (text.endsWith("|") && !text.endsWith("\\|")) text = text.slice(0, -1);
  return text.split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, "|"));
}

/** Whether a table starts at line i: a line with a bar, and a divider under it. */
function startsTable(lines: string[], i: number): boolean {
  return lines[i].includes("|") && i + 1 < lines.length && tableDivider.test(lines[i + 1]) && lines[i + 1].includes("-");
}

function startsBlock(line: string): boolean {
  return fence.test(line) || heading.test(line) || rule.test(line) || bullet.test(line) || numbered.test(line) || quote.test(line);
}

export function parse(source: string): Block[] {
  const lines = source.replace(/\r\n?/g, "\n").split("\n");
  const out: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (line.trim() === "") {
      i++;
      continue;
    }

    const f = fence.exec(line);
    if (f) {
      const close = new RegExp("^ {0,3}" + f[1][0] + "{" + f[1].length + ",}\\s*$");
      const body: string[] = [];
      i++;
      // A block with no closing fence runs to the end: that is a reply still
      // being written.
      while (i < lines.length && !close.test(lines[i])) body.push(lines[i++]);
      const closed = i < lines.length; // its closing fence was found (P9-04)
      i++;
      out.push({ kind: "code", lang: f[2], text: body.join("\n"), closed });
      continue;
    }

    const h = heading.exec(line);
    if (h) {
      out.push({ kind: "h", level: h[1].length, text: h[2] });
      i++;
      continue;
    }

    if (rule.test(line)) {
      out.push({ kind: "rule" });
      i++;
      continue;
    }

    if (quote.test(line)) {
      const body: string[] = [];
      while (i < lines.length && quote.test(lines[i])) body.push(quote.exec(lines[i++])![1]);
      out.push({ kind: "quote", text: body.join("\n") });
      continue;
    }

    const first = bullet.exec(line) ?? numbered.exec(line);
    if (first) {
      const ordered = !bullet.test(line);
      const marker = ordered ? numbered : bullet;
      const items: string[] = [];
      while (i < lines.length) {
        const m = marker.exec(lines[i]);
        if (!m) break;
        // What belongs to an item: its first line, then every line indented
        // under it. Blank lines are kept only when more of the item follows.
        const indent = m[1].length + 2;
        const body = [m[3]];
        i++;
        while (i < lines.length) {
          const next = lines[i];
          if (next.trim() === "") {
            const after = lines[i + 1];
            if (after !== undefined && after.trim() !== "" && /^\s/.test(after) && after.search(/\S/) >= indent) {
              body.push("");
              i++;
              continue;
            }
            break;
          }
          if (next.search(/\S/) >= indent) body.push(next.slice(indent));
          else if (!startsBlock(next) && !marker.test(next)) body.push(next.trim());
          else break;
          i++;
        }
        items.push(body.join("\n"));
        // One blank line between items keeps the list whole.
        if (i < lines.length && lines[i].trim() === "" && i + 1 < lines.length && marker.test(lines[i + 1])) i++;
      }
      out.push({ kind: "list", ordered, start: ordered ? Number(first[2]) : 1, items });
      continue;
    }

    if (startsTable(lines, i)) {
      const head = cells(line);
      const rows: string[][] = [];
      i += 2;
      while (i < lines.length && lines[i].trim() !== "" && lines[i].includes("|")) rows.push(cells(lines[i++]));
      out.push({ kind: "table", head, rows });
      continue;
    }

    const body = [line];
    i++;
    // A table may start right under a paragraph's line, with no blank line
    // between them, as GitHub reads it: models often write a bold line and
    // its table so.
    while (i < lines.length && lines[i].trim() !== "" && !startsBlock(lines[i]) && !startsTable(lines, i)) body.push(lines[i++]);
    out.push({ kind: "p", text: body.join("\n") });
  }
  return out;
}
