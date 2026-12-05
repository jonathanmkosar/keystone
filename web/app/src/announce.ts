// One line for a screen reader, shared by the whole app: "Copied", "Saved",
// "Keystone replied". It is a status line outside the page's own boxes, never
// seen, so a button that changes its words need not be a live region itself
// and a reply is said once when it is done, not word by word as it arrives.

let line: HTMLElement | null = null;
let timer: number | undefined;

/** Says the words once to a screen reader. The same words twice are said twice. */
export function announce(words: string): void {
  if (typeof document === "undefined") return;
  if (!line) {
    line = document.createElement("div");
    line.className = "offscreen"; // chat.css
    line.setAttribute("role", "status");
    document.body.appendChild(line);
  }
  // Emptied first, and filled a moment later, so a reader hears a change
  // even when the words are the ones it said last.
  line.textContent = "";
  window.clearTimeout(timer);
  const to = line;
  timer = window.setTimeout(() => {
    to.textContent = words;
  }, 100);
}
