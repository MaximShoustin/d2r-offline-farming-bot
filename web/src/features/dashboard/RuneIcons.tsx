import "./rune-icons.css";

// Icon order follows the rows in the supplied rune sheet.
const artwork = [
  "El", "Eld", "Tir", "Nef", "Eth", "Ith", "Tal", "Ral", "Ort", "Thul", "Amn",
  "Sol", "Shael", "Dol", "Hel", "Io", "Lum", "Ko", "Fal", "Lem", "Pul", "Um",
  "Mal", "Ist", "Gul", "Vex", "Ohm", "Lo", "Sur", "Ber", "Jah", "Cham", "Zod",
];

/** RuneIcons displays cropped rune icons and quantities with accessible names. */
export function RuneIcons({ runes, stash = false }: { runes: Array<{ name: string; count: number }>; stash?: boolean }) {
  if (!runes.length) return <>None</>;
  const ordered = stash ? [...runes].sort((a, b) => artwork.indexOf(a.name.replace(/ Rune$/i, "")) - artwork.indexOf(b.name.replace(/ Rune$/i, ""))) : runes;
  return <span className={stash ? "rune-icons rune-stash-grid" : "rune-icons"}>{ordered.map(({ name, count }) => {
    const index = artwork.indexOf(name.replace(/ Rune$/i, ""));
    return <span className={count === 0 ? "rune-icon rune-icon-empty" : "rune-icon"} key={name} tabIndex={0} aria-label={`${name}, ${count}`} data-tooltip={name}>
      {index >= 0
        ? <span className="rune-symbol" data-column={index % 11} data-row={Math.floor(index / 11)} aria-hidden="true" />
        : <span aria-hidden="true">{name}</span>}
      <span className="rune-count" aria-hidden="true">{count}</span>
    </span>;
  })}</span>;
}

/** RuneLoot groups observed rune names for the report. */
export function RuneLoot({ names }: { names: string[] }) {
  const counts = new Map<string, number>();
  for (const name of names) counts.set(name, (counts.get(name) ?? 0) + 1);
  return <RuneIcons runes={[...counts].map(([name, count]) => ({ name, count }))} />;
}
