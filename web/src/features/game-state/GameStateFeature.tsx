import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { getGameFeed, type GameFeed } from "../../api/client";
import type { StatusDTO } from "../../api/generated";
import { Button, PageHeader } from "../../app/ui";

type Display = "stopped" | "live" | "paused";

export function GameStateFeature({ status, clearedThrough, onClear }: {
  status: StatusDTO | null;
  clearedThrough: number;
  onClear: (sequence: number) => void;
}) {
  const { t } = useTranslation();
  const [display, setDisplay] = useState<Display>("stopped");
  const [feed, setFeed] = useState<GameFeed | null>(null);
  const [failed, setFailed] = useState(false);
  const [search, setSearch] = useState("");
  const events = feed?.events.filter((event) => event.sequence > clearedThrough) ?? [];
  const query = search.trim().toLowerCase();
  const visibleEvents = query ? events.filter((event) => [
    event.at, event.source, event.action, label(event.action), eventSummary(event.data),
    event.error, JSON.stringify(event.data),
  ].join(" ").toLowerCase().includes(query)) : events;
  const [pausedStatus, setPausedStatus] = useState<StatusDTO | null>(null);
  const displayedStatus = display === "paused" ? pausedStatus : status;
  const compatibility = displayedStatus?.compatibility;

  useEffect(() => {
    if (display !== "live") return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      try {
        const next = await getGameFeed(controller.signal);
        if (!controller.signal.aborted) {
          setFeed(next);
          setFailed(false);
        }
      } catch {
        if (!controller.signal.aborted) setFailed(true);
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(() => void refresh(), 500);
      }
    }
    void refresh();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [display]);

  return <>
    <PageHeader compact title={t("navigation.game-state")} actions={<>
      <Button disabled={display === "live"} onClick={() => setDisplay("live")}>
        {t(display === "paused" ? "gameState.resume" : "gameState.start")}
      </Button>
      <Button variant="secondary" disabled={display !== "live"} onClick={() => {
        setPausedStatus(status);
        setDisplay("paused");
      }}>
        {t("gameState.pause")}
      </Button>
      <Button variant="secondary" disabled={display === "stopped"} onClick={() => {
        setDisplay("stopped");
        setFeed(null);
        setFailed(false);
        setPausedStatus(null);
      }}>
        {t("gameState.stop")}
      </Button>
      <Button variant="secondary" disabled={display === "stopped" || events.length === 0}
        onClick={() => onClear(events[0].sequence)}>
        {t("gameState.clear")}
      </Button>
    </>} />
    <section aria-label={t("navigation.game-state")}>
      <p role="status">{t(`gameState.${display}`)}</p>
      {compatibility?.reason === "d2r_version_unsupported" && <p>
        {t(compatibility.game_state_mode === "read_only" ? "gameState.readOnlyVersion" : "gameState.unsupportedVersion", {
          actual: compatibility.actual_version, supported: compatibility.supported_version,
        })}
      </p>}
      {display !== "stopped" && <>
        {feed?.snapshot?.Valid && <p>{t("gameState.position", {
          x: feed.snapshot.PosX, y: feed.snapshot.PosY,
        })}</p>}
        {displayedStatus && <Expandable className="game-state-details" summary={t("gameState.statusDetails")}>
          <Fields value={{
            D2R: displayedStatus.d2r,
            compatibility: displayedStatus.compatibility,
            automation_world: displayedStatus.world,
            selection: displayedStatus.selection,
          }} />
        </Expandable>}
        <label className="game-state-search">
          {t("gameState.search")}
          <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} />
        </label>
        {failed && <p role="alert">{t("gameState.feedFailed")}</p>}
        {visibleEvents.length > 0
          ? <div className="game-state-output">{visibleEvents.map((event) => <Expandable key={event.sequence} className="game-state-event" summary={<>
                <time dateTime={event.at} title={event.at}>{event.at.slice(11, 23)}</time>{" "}
                <strong>{label(event.action)}</strong>{" "}
                <span>{eventSummary(event.data)}</span>
              </>}>
              <Fields value={{ source: event.source, action: event.action, error: event.error, data: event.data }} />
            </Expandable>)}</div>
          : <p>{t(events.length > 0 ? "gameState.noMatches" : "gameState.waiting")}</p>}
        {feed?.snapshot && <Expandable className="game-state-details" summary={t("gameState.latestRead")}>
          <div className="game-state-output"><Fields value={feed.snapshot} /></div>
        </Expandable>}
      </>}
    </section>
  </>;
}

function Expandable({ summary, children, className }: { summary: ReactNode; children: ReactNode; className?: string }) {
  const [open, setOpen] = useState(false);
  return <details className={className} onToggle={(event) => setOpen(event.currentTarget.open)}>
    <summary>{summary}</summary>
    {open && children}
  </details>;
}

function label(key: string): string {
  const words = key.replace(/([a-z0-9])([A-Z])/g, "$1 $2").replaceAll("_", " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

function record(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" ? value as Record<string, unknown> : {};
}

function eventSummary(value: unknown): string {
  const data = record(value);
  if (typeof data.window === "string") return label(data.window);
  const item = record(data.item ?? value);
  if (typeof item.Name === "string") {
    const previous = record(data.previous).Location;
    const location = typeof item.Location === "string" ? label(item.Location) : "";
    const transition = typeof previous === "string" && location ? `${label(previous)} → ${location}` : location;
    return [item.Name, transition].filter(Boolean).join(" · ");
  }
  const from = record(data.from);
  const to = record(data.to);
  if (typeof from.X === "number" && typeof from.Y === "number" && typeof to.X === "number" && typeof to.Y === "number") {
    return `(${from.X}, ${from.Y}) → (${to.X}, ${to.Y})`;
  }
  if (typeof data.screen_x === "number" && typeof data.screen_y === "number") {
    return `(${data.screen_x}, ${data.screen_y})`;
  }
  return [data.key, data.button, data.character].find((entry): entry is string => typeof entry === "string") ?? "";
}

function Fields({ value }: { value: unknown }) {
  if (value === null || typeof value !== "object") return <span>{value == null ? "—" : String(value)}</span>;
  const fields = Object.entries(value).filter(([, field]) => field !== undefined);
  if (fields.length === 0) return <span>—</span>;
  return <dl className="game-state-fields">
    {fields.map(([key, field]) => <div key={key}>
      <dt>{Array.isArray(value) ? Number(key) + 1 : label(key)}</dt>
      <dd>{field !== null && typeof field === "object"
        ? <Expandable summary={tally(field)}><Fields value={field} /></Expandable>
        : <Fields value={field} />}</dd>
    </div>)}
  </dl>;
}

function tally(value: object): string {
  if (Array.isArray(value)) return `${value.length} items`;
  return `${Object.keys(value).length} fields`;
}
