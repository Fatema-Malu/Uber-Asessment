import type { ExpectedPoint, HourProfile } from "../../lib/api";
import { hourLabel, trips } from "../../lib/format";

/** The chart's data as a table: accessible alternative and exact numbers. */
export function ProfileTable({ profile, expected }: { profile: HourProfile[]; expected: ExpectedPoint[] }) {
  const expectedByHour = new Map(expected.map((e) => [e.hour, e.trips]));
  return (
    <details className="table-toggle">
      <summary>View as table</summary>
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th scope="col">Hour</th>
              <th scope="col">10th pct</th>
              <th scope="col">Median</th>
              <th scope="col">90th pct</th>
              <th scope="col">Expected</th>
            </tr>
          </thead>
          <tbody>
            {profile.map((p) => {
              const exp = expectedByHour.get(p.hour);
              return (
                <tr key={p.hour}>
                  <th scope="row">{hourLabel(p.hour)}</th>
                  <td>{trips(p.p10)}</td>
                  <td>{trips(p.p50)}</td>
                  <td>{trips(p.p90)}</td>
                  <td>{exp === undefined ? "—" : trips(exp)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </details>
  );
}
