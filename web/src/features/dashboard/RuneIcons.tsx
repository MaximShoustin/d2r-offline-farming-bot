import { useEffect, useState } from "react";
import { getHarvestRunePreferences, saveHarvestRunePreference, type GameFeed, type HarvestRunePreference } from "../../api/client";
import { ApiError } from "../../api/generated";
import "./rune-icons.css";

// Icon order follows the rows in the supplied rune sheet.
const artwork = [
  "El", "Eld", "Tir", "Nef", "Eth", "Ith", "Tal", "Ral", "Ort", "Thul", "Amn",
  "Sol", "Shael", "Dol", "Hel", "Io", "Lum", "Ko", "Fal", "Lem", "Pul", "Um",
  "Mal", "Ist", "Gul", "Vex", "Ohm", "Lo", "Sur", "Ber", "Jah", "Cham", "Zod",
];

/** RuneIcons displays cropped rune icons and quantities with accessible names. */
export function RuneIcons({ runes, stash = false }: { runes: Array<{ name: string; count?: number; choice?: { checked: boolean; busy: boolean; change: (checked: boolean) => void } }>; stash?: boolean }) {
  if (!runes.length) return <>None</>;
  const ordered = stash ? [...runes].sort((a, b) => artwork.indexOf(a.name.replace(/ Rune$/i, "")) - artwork.indexOf(b.name.replace(/ Rune$/i, ""))) : runes;
  return <span className={stash ? "rune-icons rune-stash-grid" : "rune-icons"}>{ordered.map(({ name, count, choice }) => {
    const index = artwork.indexOf(name.replace(/ Rune$/i, ""));
    return <span className={count === 0 ? "rune-icon rune-icon-empty" : "rune-icon"} key={name} tabIndex={0} aria-label={`${name}, ${count ?? "count unavailable"}`} data-tooltip={name}>
      {index >= 0
        ? <span className="rune-symbol" data-column={index % 11} data-row={Math.floor(index / 11)} aria-hidden="true" />
        : <span aria-hidden="true">{name}</span>}
      <span className="rune-count" aria-hidden="true">{count ?? "–"}</span>
      {choice && <input type="checkbox" className="rune-collect" aria-label={`Collect ${name}`} checked={choice.checked}
        disabled={choice.busy} onChange={event => choice.change(event.currentTarget.checked)} />}
    </span>;
  })}</span>;
}

/** RuneStashPanel pairs verified stash counts with saved pickup choices. */
export function RuneStashPanel({ stash }: { stash?: GameFeed["rune_stash"] }) {
  const [preferences, setPreferences] = useState<HarvestRunePreference[]>();
  const [saving, setSaving] = useState<string>();
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    void getHarvestRunePreferences(controller.signal).then(items => {
      if (!controller.signal.aborted) setPreferences(items);
    }).catch(failure => {
      if (!controller.signal.aborted && !(failure instanceof ApiError && failure.status === 503)) {
        setError("Rune collection choices couldn’t be loaded.");
      }
    });
    return () => controller.abort();
  }, []);

  async function change(code: string, collect: boolean) {
    setSaving(code);
    setError("");
    try {
      await saveHarvestRunePreference(code, collect);
      setPreferences(items => items?.map(item => item.code === code ? { ...item, collect } : item));
    } catch {
      setError("The rune collection choice couldn’t be saved.");
    } finally {
      setSaving(undefined);
    }
  }

  if (!preferences && !stash && !error) return null;
  const counts = new Map(stash?.runes.map(rune => [rune.name, rune.count]));
  const runes = preferences?.map(item => ({
    name: item.name,
    count: counts.get(item.name),
    choice: { checked: item.collect, busy: saving === item.code, change: (checked: boolean) => void change(item.code, checked) },
  })) ?? stash?.runes ?? [];
  return <section className="dashboard-panel harvest-jobs" aria-labelledby="rune-stash-title">
    <h2 id="rune-stash-title">Runes stash</h2>
    {preferences && <p>Checked runes are collected in new Lower Kurast jobs.</p>}
    {stash ? <p>Last verified <time dateTime={stash.read_at}>{new Date(stash.read_at).toLocaleString()}</time></p>
      : <p>Open the Runes stash tab in D2R to read its counts.</p>}
    {error && <p role="alert">{error}</p>}
    {runes.length > 0 && <RuneIcons runes={runes} stash />}
  </section>;
}
