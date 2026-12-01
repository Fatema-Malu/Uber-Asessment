import { useCallback, useEffect, useState } from "react";
import { fetchRecommendation, type Recommendation, type Scenario } from "../lib/api";

const REFRESH_MS = 5 * 60 * 1000; // the forecast itself only updates every ~15 minutes

interface State {
  data?: Recommendation;
  error?: string;
  loading: boolean;
}

/** Loads the recommendation for a scenario and refreshes it periodically. */
export function useRecommendation(scenario: Scenario) {
  const [state, setState] = useState<State>({ loading: true });
  const [tick, setTick] = useState(0);
  const refresh = useCallback(() => setTick((t) => t + 1), []);

  useEffect(() => {
    const ctrl = new AbortController();
    setState((s) => ({ ...s, loading: true }));
    fetchRecommendation(scenario, ctrl.signal)
      .then((data) => setState({ data, loading: false }))
      .catch((err: Error) => {
        if (!ctrl.signal.aborted) setState((s) => ({ ...s, error: err.message, loading: false }));
      });
    return () => ctrl.abort();
  }, [scenario, tick]);

  useEffect(() => {
    const id = setInterval(refresh, REFRESH_MS);
    return () => clearInterval(id);
  }, [refresh]);

  return { ...state, refresh };
}
