interface Props {
  label: string;
  value: string;
  hint?: string;
}

/** A labelled headline number. */
export function Stat({ label, value, hint }: Props) {
  return (
    <div className="stat">
      <span className="stat-label">{label}</span>
      <span className="stat-value">{value}</span>
      {hint && <span className="stat-hint">{hint}</span>}
    </div>
  );
}
