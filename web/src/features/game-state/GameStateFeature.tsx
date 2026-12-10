import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { getGameFeed, type GameFeed } from "../../api/client";
import type { StatusDTO } from "../../api/generated";
import { Button, PageHeader } from "../../app/ui";

type Display = "stopped" | "live" | "paused";

export function GameStateFeature({ status }: { status: StatusDTO | null }) {
  const { t } = useTranslation();
  const [display, setDisplay] = useState<Display>("stopped");
  const [feed, setFeed] = useState<GameFeed | null>(null);
  const [failed, setFailed] = useState(false);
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
    </>} />
    <section aria-label={t("navigation.game-state")}>
      <p role="status">{t(`gameState.${display}`)}</p>
      {compatibility?.reason === "d2r_version_unsupported" && <p>
        {t(feed?.snapshot?.Valid ? "gameState.readOnlyVersion" : "gameState.unsupportedVersion", {
          actual: compatibility.actual_version, supported: compatibility.supported_version,
        })}
      </p>}
      {display !== "stopped" && <>
        {feed?.snapshot?.Valid && <p>{t("gameState.position", {
          x: feed.snapshot.PosX, y: feed.snapshot.PosY,
        })}</p>}
        {displayedStatus && <pre className="game-state-output">{JSON.stringify({
          d2r: displayedStatus.d2r,
          compatibility: displayedStatus.compatibility,
          world: displayedStatus.world,
          selection: displayedStatus.selection,
        }, null, 2)}</pre>}
        {failed && <p role="alert">{t("gameState.feedFailed")}</p>}
        {feed?.events.length
          ? <pre className="game-state-output">{feed.events.map((event) =>
              `${event.at} ${event.source} ${event.action} ${JSON.stringify(event.data)}${event.error ? ` (${event.error})` : ""}`,
            ).join("\n")}</pre>
          : <p>{t("gameState.waiting")}</p>}
        {feed?.snapshot && <details>
          <summary>{t("gameState.latestRead")}</summary>
          <pre className="game-state-output">{JSON.stringify(feed.snapshot, null, 2)}</pre>
        </details>}
      </>}
    </section>
  </>;
}
