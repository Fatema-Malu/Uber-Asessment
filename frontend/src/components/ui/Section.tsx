import type { ReactNode } from "react";

interface Props {
  title: string;
  meta?: string;
  children: ReactNode;
}

/** A ruled section with a small-caps title; the page's only container. */
export function Section({ title, meta, children }: Props) {
  return (
    <section className="section">
      <header className="section-head">
        <h2 className="label">{title}</h2>
        {meta && <span className="section-meta">{meta}</span>}
      </header>
      {children}
    </section>
  );
}
