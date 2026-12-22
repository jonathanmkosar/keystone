// The i beside a short line, and the dialog it opens (decision 1089). A
// screen says one short thing; what someone may want to know besides is a
// few short points in here. The browser's own dialog keeps the focus in it,
// closes on Escape and gives the focus back to the i.
import { useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Icon } from "./Icon";
import "./info.css";

export function Info({ title, points, facts = [] }: { title: string; points: ReactNode[]; facts?: { label: string; value: string }[] }) {
  const box = useRef<HTMLDialogElement>(null);
  return (
    <>
      <button type="button" className="info-button" aria-label={`More about ${title}`} aria-haspopup="dialog" title="More" onClick={() => box.current?.showModal()}>
        <Icon name="info" size={16} />
      </button>
      {createPortal(
        <dialog
          ref={box}
          className="info-box"
          aria-label={title}
          onClick={(e) => {
            // The dialog's own edge is its backdrop: a tap there closes it, and so does a link inside.
            if (e.target === box.current || (e.target as HTMLElement).closest("a")) box.current?.close();
          }}
        >
          <div className="info-inside">
            <h2 className="info-title">{title}</h2>
            {points.length === 1 ? (
              <p className="info-point">{points[0]}</p>
            ) : (
              <ul className="info-points">
                {points.map((p, i) => (
                  <li key={i}>{p}</li>
                ))}
              </ul>
            )}
            {facts.length > 0 && (
              <dl className="info-facts">
                {facts.map((f) => (
                  <div key={f.label}>
                    <dt>{f.label}</dt>
                    <dd>{f.value}</dd>
                  </div>
                ))}
              </dl>
            )}
            <button type="button" className="button" onClick={() => box.current?.close()}>
              Close
            </button>
          </div>
        </dialog>,
        document.body,
      )}
    </>
  );
}

/** A short line with an i at its end that holds the rest. */
export function Brief({ title, short, more, className = "set-note" }: { title: string; short: string; more: ReactNode[]; className?: string }) {
  return (
    <p className={className}>
      {short} <Info title={title} points={more} />
    </p>
  );
}
