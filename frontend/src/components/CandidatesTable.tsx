import type { Candidate } from "../lib/api";
import { signedPct, signedTrips, trips } from "../lib/format";
import { Panel } from "./ui/Panel";

interface Props {
  rows: Candidate[];
  selectedId?: number;
}

/** Runner-up areas, so the operator can see the choice was a ranking, not a guess. */
export function CandidatesTable({ rows, selectedId }: Props) {
  return (
    <Panel title="How areas compare" subtitle="Ranked in SQL by expected extra trips for the decisive hour">
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th scope="col">Area</th>
              <th scope="col">Normal</th>
              <th scope="col">Expected</th>
              <th scope="col">Gap</th>
              <th scope="col">Effect</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.area.id} className={r.area.id === selectedId ? "selected" : undefined}>
                <th scope="row">{r.area.name}</th>
                <td>{trips(r.typical_trips)}</td>
                <td>{trips(r.expected_trips)}</td>
                <td>{signedTrips(r.excess_trips)}</td>
                <td title={`${r.lift_samples} past hours`}>{signedPct(r.lift_pct)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Panel>
  );
}
