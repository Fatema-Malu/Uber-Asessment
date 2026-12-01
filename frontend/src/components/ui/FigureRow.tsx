import type { Figure } from "../../lib/api";

/** Headline numbers in a ruled row, as sent by the backend. */
export function FigureRow({ figures }: { figures: Figure[] }) {
  return (
    <dl className="figures">
      {figures.map((f) => (
        <div key={f.label} className="figure">
          <dt className="label">{f.label}</dt>
          <dd className="figure-value">{f.value}</dd>
          {f.note && <dd className="figure-note">{f.note}</dd>}
        </div>
      ))}
    </dl>
  );
}
