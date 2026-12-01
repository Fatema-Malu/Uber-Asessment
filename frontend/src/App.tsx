import { useState } from "react";
import type { Scenario } from "./lib/api";
import { useRecommendation } from "./hooks/useRecommendation";
import { Header } from "./components/Header";
import { StatusBanner } from "./components/StatusBanner";
import { DecisionCard } from "./components/DecisionCard";
import { EvidencePanel } from "./components/EvidencePanel";
import { UncertaintyPanel } from "./components/UncertaintyPanel";
import { ForecastStrip } from "./components/ForecastStrip";
import { CandidatesTable } from "./components/CandidatesTable";
import { Footer } from "./components/Footer";

export default function App() {
  const [scenario, setScenario] = useState<Scenario>("");
  const { data: rec, error, loading, refresh } = useRecommendation(scenario);

  return (
    <div className="page">
      <Header
        scenario={scenario}
        onScenario={setScenario}
        onRefresh={refresh}
        loading={loading}
        status={rec?.evidence.weather_status}
        generatedAt={rec?.generated_at}
      />
      {error && <div className="banner banner-unavailable" role="alert">Could not load the recommendation: {error}</div>}
      {!rec && !error && <p className="muted loading">Loading the current recommendation…</p>}
      {rec && (
        <main className="layout">
          <StatusBanner evidence={rec.evidence} />
          <DecisionCard rec={rec} />
          <div className="columns">
            <EvidencePanel rec={rec} />
            <UncertaintyPanel rec={rec} />
          </div>
          <div className="columns">
            <ForecastStrip hours={rec.evidence.window} live={rec.evidence.weather_status !== "unavailable"} />
            <CandidatesTable rows={rec.evidence.candidates} selectedId={rec.area?.id} />
          </div>
          <Footer rec={rec} />
        </main>
      )}
    </div>
  );
}
