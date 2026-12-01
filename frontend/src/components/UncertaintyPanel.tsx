import type { Recommendation } from "../lib/api";
import { severityTone } from "../lib/format";
import { Badge } from "./ui/Badge";
import { BulletList } from "./ui/BulletList";
import { ConfidenceBadge } from "./ui/ConfidenceBadge";
import { Panel } from "./ui/Panel";

/** Why the confidence is what it is, and what could make the call wrong. */
export function UncertaintyPanel({ rec }: { rec: Recommendation }) {
  return (
    <Panel
      title="What could make this wrong"
      subtitle="Check these before acting"
      aside={<ConfidenceBadge level={rec.confidence.level} />}
    >
      <h3>Confidence notes</h3>
      <BulletList items={rec.confidence.reasons} />
      <h3>Risks</h3>
      <ul className="risks">
        {rec.risks.map((r) => (
          <li key={r.title}>
            <Badge tone={severityTone[r.severity]}>{r.severity}</Badge>
            <div>
              <strong>{r.title}</strong>
              <p className="muted">{r.detail}</p>
            </div>
          </li>
        ))}
      </ul>
    </Panel>
  );
}
