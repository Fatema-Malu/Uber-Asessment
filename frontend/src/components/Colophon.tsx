/** Data sources and decision rules, as sent by the backend. */
export function Colophon({ sources, rules }: { sources: string; rules: string }) {
  return (
    <footer className="colophon">
      <p>{sources}</p>
      <p>{rules}</p>
    </footer>
  );
}
