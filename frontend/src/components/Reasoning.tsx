import type { Recommendation } from "../lib/api";
import { NumberedList } from "./ui/NumberedList";
import { Section } from "./ui/Section";

/** Why the call was made, what weakens it, and what could make it wrong. */
export function Reasoning({ rec }: { rec: Recommendation }) {
  const { why, confidence, risks } = rec;
  return (
    <div className="stack">
      {why.length > 0 && (
        <Section title="Reasoning">
          <NumberedList items={why} />
        </Section>
      )}
      {confidence.reasons.length > 0 && (
        <Section title="Confidence" meta={confidence.level}>
          <NumberedList items={confidence.reasons} />
        </Section>
      )}
      <Section title="Could be wrong if">
        <ul className="risks">
          {risks.map((r) => (
            <li key={r.title}>
              <span className="risk-title">{r.title}</span>
              <span className="risk-detail">{r.detail}</span>
            </li>
          ))}
        </ul>
      </Section>
    </div>
  );
}
