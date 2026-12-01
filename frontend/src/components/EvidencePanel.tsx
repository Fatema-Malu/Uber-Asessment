import type { Recommendation } from "../lib/api";
import { BulletList } from "./ui/BulletList";
import { Panel } from "./ui/Panel";
import { DemandChart } from "./chart/DemandChart";
import { ProfileTable } from "./chart/ProfileTable";

/** Why this call: the reasoning in words, then the demand curve that backs it. */
export function EvidencePanel({ rec }: { rec: Recommendation }) {
  const { profile, profile_area, profile_day, profile_expected = [] } = rec.evidence;
  return (
    <Panel title="Why" subtitle="The reasoning and the data behind it">
      <BulletList items={rec.why} />
      {profile && profile_area && (
        <>
          <h3>Demand in {profile_area.name} on a typical {profile_day}</h3>
          <DemandChart profile={profile} expected={profile_expected} />
          <ProfileTable profile={profile} expected={profile_expected} />
        </>
      )}
    </Panel>
  );
}
