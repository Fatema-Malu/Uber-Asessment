/** Ordered list with zero-padded numerals (01, 02, …). */
export function NumberedList({ items }: { items: string[] }) {
  return (
    <ol className="numbered">
      {items.map((item, i) => (
        <li key={item}>
          <span className="numeral">{String(i + 1).padStart(2, "0")}</span>
          <span>{item}</span>
        </li>
      ))}
    </ol>
  );
}
