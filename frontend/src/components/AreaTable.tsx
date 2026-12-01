import type { Candidate } from "../lib/api";
import { signed, trips } from "../lib/format";

/** The SQL ranking for the decisive hour; the recommended area is marked. */
export function AreaTable({ rows }: { rows: Candidate[] }) {
  return (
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
            <tr key={r.area.id} className={r.selected ? "is-selected" : undefined}>
              <th scope="row">{r.area.name}</th>
              <td>{trips(r.typical_trips)}</td>
              <td>{trips(r.expected_trips)}</td>
              <td>{signed(r.excess_trips)}</td>
              <td>{signed(r.lift_pct, "%")}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
