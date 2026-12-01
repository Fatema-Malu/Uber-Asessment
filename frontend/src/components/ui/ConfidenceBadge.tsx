import type { Level } from "../../lib/api";
import { levelTone } from "../../lib/format";
import { Badge } from "./Badge";

export function ConfidenceBadge({ level }: { level: Level }) {
  return <Badge tone={levelTone[level]}>{level} confidence</Badge>;
}
