import { useEffect, useState } from "react";
import { getHarvestRunePreferences, saveHarvestRunePreference, type HarvestRunePreference } from "../../api/client";
import { ApiError } from "../../api/generated";

/** LootCollectionPanel controls non-rune pickups for new Lower Kurast jobs. */
export function LootCollectionPanel() {
  const [choices, setChoices] = useState<HarvestRunePreference[]>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    void getHarvestRunePreferences(controller.signal, "loot").then(items => {
      if (!controller.signal.aborted) setChoices(items);
    }).catch(failure => {
      if (!controller.signal.aborted && !(failure instanceof ApiError && failure.status === 503)) {
        setError("Loot collection choices couldn’t be loaded.");
      }
    });
    return () => controller.abort();
  }, []);

  async function save(code: string, collect: boolean) {
    setSaving(true);
    setError("");
    try {
      await saveHarvestRunePreference(code, collect, "loot");
      setChoices(items => items?.map(item => item.code === code ? { ...item, collect } : item));
    } catch {
      setError("The loot collection choice couldn’t be saved. Try again.");
    } finally {
      setSaving(false);
    }
  }

  if (!choices && !error) return null;
  return <section className="dashboard-panel harvest-jobs" aria-labelledby="loot-collection-title">
    <h2 id="loot-collection-title">Loot collection</h2>
    <p>Applies to new Lower Kurast jobs.</p>
    {choices?.map(item => <label className="check" key={item.code}>
      <input type="checkbox" checked={item.collect} disabled={saving}
        onChange={event => void save(item.code, event.currentTarget.checked)} />
      Collect {item.name.toLowerCase()}
    </label>)}
    {error && <p role="alert">{error}</p>}
  </section>;
}
