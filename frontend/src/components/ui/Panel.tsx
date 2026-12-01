import type { ReactNode } from "react";

interface Props {
  title: string;
  subtitle?: string;
  aside?: ReactNode;
  className?: string;
  children: ReactNode;
}

/** A titled card section; every block on the page uses it. */
export function Panel({ title, subtitle, aside, className = "", children }: Props) {
  return (
    <section className={`panel ${className}`}>
      <header className="panel-head">
        <div>
          <h2>{title}</h2>
          {subtitle && <p className="muted">{subtitle}</p>}
        </div>
        {aside}
      </header>
      {children}
    </section>
  );
}
