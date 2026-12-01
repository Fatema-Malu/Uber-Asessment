import type { ReactNode } from "react";
import type { Tone } from "../../lib/format";

const icons: Record<Tone, string> = { good: "●", warn: "▲", bad: "■", info: "◆", neutral: "○" };

/** Status pill. Always icon + text, so meaning never relies on colour alone. */
export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span className={`badge badge-${tone}`}>
      <span aria-hidden="true">{icons[tone]}</span>
      {children}
    </span>
  );
}
