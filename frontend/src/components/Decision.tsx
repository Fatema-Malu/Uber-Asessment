import type { Recommendation } from "../lib/api";
import { FigureRow } from "./ui/FigureRow";

/** The one recommendation: kicker, headline, summary and its numbers. */
export function Decision({ rec }: { rec: Recommendation }) {
  const followUp = rec.stand_down ?? rec.watch;
  return (
    <section className={`decision is-${rec.action}`} aria-live="polite">
      {rec.notice && <p className="notice">{rec.notice}</p>}
      <p className="kicker">{rec.kicker}</p>
      <h1 className="headline">{rec.headline}</h1>
      <p className="summary">{rec.summary}</p>
      <FigureRow figures={rec.figures} />
      {followUp && <p className="follow-up">{followUp}</p>}
    </section>
  );
}
