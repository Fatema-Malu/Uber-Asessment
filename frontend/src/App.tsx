import { useState } from "react";
import { useRecommendation } from "./hooks/useRecommendation";
import { Masthead } from "./components/Masthead";
import { Decision } from "./components/Decision";
import { Reasoning } from "./components/Reasoning";
import { Timetable } from "./components/Timetable";
import { AreaTable } from "./components/AreaTable";
import { Colophon } from "./components/Colophon";
import { Section } from "./components/ui/Section";
import { DemandChart } from "./components/chart/DemandChart";
import { ProfileTable } from "./components/chart/ProfileTable";

export default function App() {
  const [scenario, setScenario] = useState("");
  const { data: rec, error, loading } = useRecommendation(scenario);
  const ev = rec?.evidence;

  return (
    <div className={`page${loading && rec ? " is-loading" : ""}`}>
      <Masthead rec={rec} scenario={scenario} onScenario={setScenario} />
      {error && <p className="state" role="alert">{error}</p>}
      {!rec && !error && <p className="state">Loading…</p>}
      {rec && ev && (
        <main>
          <Decision rec={rec} />
          <div className="grid">
            <div className="stack">
              {ev.profile && ev.profile_title && (
                <Section title="Demand" meta={ev.profile_title}>
                  <DemandChart profile={ev.profile} expected={ev.profile_expected ?? []} />
                  <ProfileTable profile={ev.profile} expected={ev.profile_expected ?? []} />
                </Section>
              )}
              <Section title="Next hours">
                <Timetable hours={ev.window} />
              </Section>
              {ev.candidates.length > 0 && (
                <Section title="Areas ranked">
                  <AreaTable rows={ev.candidates} />
                </Section>
              )}
            </div>
            <Reasoning rec={rec} />
          </div>
          <Colophon sources={rec.sources} rules={rec.rules} />
        </main>
      )}
    </div>
  );
}
