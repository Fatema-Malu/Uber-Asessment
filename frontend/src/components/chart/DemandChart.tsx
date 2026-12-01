import { useState } from "react";
import type { ExpectedPoint, HourProfile } from "../../lib/api";
import { hourLabel, trips } from "../../lib/format";
import { linear, niceTicks } from "./scale";

const W = 640;
const H = 240;
const M = { top: 12, right: 12, bottom: 26, left: 44 };

interface Props {
  profile: HourProfile[];
  expected: ExpectedPoint[];
}

/**
 * Normal demand by hour (median line inside a 10th–90th percentile band) with the
 * forecast-adjusted expectation for the look-ahead hours as markers. If a marker
 * sits above the band, the coming hour is abnormal, which is the point of the chart.
 */
export function DemandChart({ profile, expected }: Props) {
  const [hover, setHover] = useState<number | null>(null);
  const yMax = Math.max(...profile.map((p) => p.p90), ...expected.map((e) => e.trips), 1) * 1.08;
  const ticks = niceTicks(yMax);
  const x = linear([0, 23], [M.left, W - M.right]);
  const y = linear([0, ticks[ticks.length - 1]], [H - M.bottom, M.top]);

  const band = [
    ...profile.map((p) => `${x(p.hour)},${y(p.p90)}`),
    ...[...profile].reverse().map((p) => `${x(p.hour)},${y(p.p10)}`),
  ].join(" ");
  const median = profile.map((p) => `${x(p.hour)},${y(p.p50)}`).join(" ");
  const step = x(1) - x(0);

  const hovered = hover === null ? undefined : profile.find((p) => p.hour === hover);
  const hoveredExpected = expected.find((e) => e.hour === hover);

  return (
    <div className="chart">
      <ul className="legend">
        <li><span className="swatch swatch-band" />Normal range (10th–90th pct) and median</li>
        <li><span className="swatch swatch-expected" />Expected with forecast</li>
      </ul>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Typical trips per hour with expected demand for the next hours">
        {ticks.map((t) => (
          <g key={t}>
            <line className="grid" x1={M.left} x2={W - M.right} y1={y(t)} y2={y(t)} />
            <text className="axis" x={M.left - 6} y={y(t)} dy="0.32em" textAnchor="end">{trips(t)}</text>
          </g>
        ))}
        {[0, 3, 6, 9, 12, 15, 18, 21].map((h) => (
          <text key={h} className="axis" x={x(h)} y={H - 8} textAnchor="middle">{hourLabel(h)}</text>
        ))}

        <polygon className="band" points={band} />
        <polyline className="median" points={median} />
        {hovered && <line className="crosshair" x1={x(hovered.hour)} x2={x(hovered.hour)} y1={M.top} y2={H - M.bottom} />}
        {expected.map((e) => (
          <circle key={e.time} className="expected" cx={x(e.hour)} cy={y(e.trips)} r={5} />
        ))}

        {profile.map((p) => (
          <rect key={p.hour} className="hit" x={x(p.hour) - step / 2} y={M.top} width={step} height={H - M.top - M.bottom}
            onMouseEnter={() => setHover(p.hour)} onMouseLeave={() => setHover(null)} />
        ))}
      </svg>

      {hovered && (
        <div className="tooltip" style={{ left: `${(x(hovered.hour) / W) * 100}%` }}>
          <strong>{hourLabel(hovered.hour)}</strong>
          <span>Median {trips(hovered.p50)} trips</span>
          <span>Range {trips(hovered.p10)}–{trips(hovered.p90)}</span>
          {hoveredExpected && <span>Expected {trips(hoveredExpected.trips)}</span>}
          <span className="muted">{hovered.samples} dry weeks</span>
        </div>
      )}
    </div>
  );
}
