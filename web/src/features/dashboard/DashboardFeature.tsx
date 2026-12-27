import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { gameFeedDifficulty, getGameFeed, type GameFeed, type LiveConnectionState } from "../../api/client";
import type { CatalogDTO, RunCatalogEntry, StatusDTO } from "../../api/generated";
import { Button, StateMessage } from "../../app/ui";
import { characterAvailabilityText } from "../../app/characterReasons";
import { CharacterSetupWizard } from "../characters/CharacterSetupWizard";
import { farmReadyReasonText } from "../characters/characterReasonText";
import { DashboardHeader } from "./DashboardHeader";
import { DashboardStats } from "./DashboardStats";
import { FarmingPanel } from "./FarmingPanel";
import { HarvestJobsPanel } from "./HarvestJobs";
import { RuneStashPanel } from "./RuneIcons";
import { LootCollectionPanel } from "./LootCollectionPanel";
import { ActiveRunPanel } from "./ActiveRunPanel";
import { dashboardRunName } from "./dashboardText";
import "./dashboard.css";
import { presentDifficultyName } from "../../i18n/presenters";

interface Props {
  historyRefreshKey?: number;
  status: StatusDTO | null;
  catalog: CatalogDTO | null;
  connection: LiveConnectionState;
  error: string;
  selectionError: string;
  character: string;
  difficulty: string;
  confirmedDifficultyLabel: string;
  appDifficultyLabel: string;
  draftDiffers: boolean;
  selectionNeedsApply: boolean;
  needsFirstRoute: boolean;
  liveLocked: boolean;

  selectionRuns: RunCatalogEntry[] | null;
  configuredQueue: string[];
  queueStartLocked: boolean;
  selectionApplyLocked: boolean;
  applying: boolean;
  commandPending: boolean;
  hotkeys: { pause: string; stopAfterRun: string; emergencyStop: string };
  startFailureText: string;
  queueWarning: string;
  inputNotReady: boolean;
  routeWorkflowBusy: boolean;
  onOpenRoutes(runID: string): void;
  onRefresh(): Promise<void>;
  onApplySelection(): void;
  onStartQueue(): void;
  onResumeQueue(): void;
}

/** DashboardFeature coordinates the idle dashboard while App keeps Core commands and navigation. */
export function DashboardFeature(props: Props) {
  const { t } = useTranslation();
  const {
    status, catalog, connection, error, selectionError, character, confirmedDifficultyLabel,
    appDifficultyLabel, selectionNeedsApply, needsFirstRoute, liveLocked, selectionRuns,
    configuredQueue, queueStartLocked, selectionApplyLocked, applying, commandPending, startFailureText,
    queueWarning, inputNotReady, routeWorkflowBusy, hotkeys, onOpenRoutes, onRefresh,
    onApplySelection, onStartQueue, onResumeQueue,
  } = props;
  const [setupCharacter, setSetupCharacter] = useState("");
  const readOnly = status?.compatibility.game_state_mode === "read_only";
  const attachedPID = readOnly && status?.d2r.state === "attached" ? status.d2r.pid : undefined;
  const [liveFeed, setLiveFeed] = useState<{ pid: number; feed: GameFeed }>();
  useEffect(() => {
    if (!attachedPID || connection !== "connected") return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      try {
        const feed = await getGameFeed(controller.signal);
        if (!controller.signal.aborted && attachedPID) setLiveFeed({ pid: attachedPID, feed });
      } catch {
        if (!controller.signal.aborted) setLiveFeed(undefined);
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(() => void refresh(), 1500);
      }
    }
    void refresh();
    return () => {
      controller.abort();
      clearTimeout(timer);
      setLiveFeed(undefined);
    };
  }, [attachedPID, connection]);
  const currentFeed = liveFeed && liveFeed.pid === attachedPID && connection === "connected" ? liveFeed.feed : undefined;
  const liveSnapshot = currentFeed?.snapshot ?? null;
  const runeStash = currentFeed?.rune_stash;
  const liveDifficulty = gameFeedDifficulty(liveSnapshot);
  const viewedCatalogEntry = catalog?.characters.find((entry) => entry.name === character);
  const viewedFarmReadyBlocked = !!viewedCatalogEntry && viewedCatalogEntry.selectable && !viewedCatalogEntry.farm_ready;
  const activeRun = (selectionRuns ?? catalog?.runs ?? []).find((entry) => entry.run_id === status?.active_run_id);
  const nextRunID = status?.state === "paused_between_runs" ? status.queue.entries[status.queue.index] : undefined;
  const activeRunName = activeRun ? dashboardRunName(activeRun.run_id, t) : undefined;
  const nextRunName = nextRunID ? dashboardRunName(nextRunID, t) : undefined;

  return <div className="dashboard-feature">
    <DashboardHeader
      status={status}
      connection={connection}
      character={character}
      difficultyLabel={appDifficultyLabel}
      confirmedDifficultyLabel={confirmedDifficultyLabel}
      liveDifficultyLabel={presentDifficultyName(liveDifficulty, t)}
      selectionNeedsApply={selectionNeedsApply}
      selectionError={selectionError}
      applyLocked={selectionApplyLocked}
      applying={applying}
      onApplySelection={onApplySelection}
      activeRunName={activeRunName}
    />

    {!liveLocked && status && !["idle", "idle_in_game", "stopped_error"].includes(status.state) && <ActiveRunPanel status={status} runName={activeRunName ?? nextRunName} hotkeys={hotkeys} commandPending={commandPending} resumeLocked={commandPending || liveLocked} onResume={onResumeQueue} />}

    {!liveLocked && needsFirstRoute && <section className="first-route-cta"><div><p className="eyebrow">{t("dashboard.setup.continue")}</p><h2>{t("dashboard.setup.firstRouteTitle")}</h2><p>{t("dashboard.setup.firstRouteDetail")}</p></div><Button onClick={() => onOpenRoutes("countess")}>{t("dashboard.setup.firstRouteTitle")}</Button></section>}
    {error && <StateMessage kind="error" title={t("dashboard.setup.statusFailed")}>{error}</StateMessage>}
    {!error && !status && <StateMessage kind="loading" title={t("dashboard.setup.connectingTitle")}>{t("dashboard.setup.connectingDetail")}</StateMessage>}
    {!liveLocked && catalog && viewedCatalogEntry && !viewedCatalogEntry.selectable && !(viewedCatalogEntry.reasons ?? []).includes("character_class_unsupported") && status && <StateMessage kind="error" title={t("dashboard.setup.characterNotConfigured", { character: viewedCatalogEntry.name })}>{characterAvailabilityText(viewedCatalogEntry, catalog, t)} <Button variant="secondary" onClick={() => setSetupCharacter(viewedCatalogEntry.name)}>{t("dashboard.setup.configureCharacter")}</Button></StateMessage>}
    {!liveLocked && viewedFarmReadyBlocked && <StateMessage kind="error" title={t("dashboard.setup.characterNotFarmReady")}>{(viewedCatalogEntry.farm_ready_reasons ?? []).map((reason) => farmReadyReasonText(reason, t)).join(" ") || t("dashboard.setup.bindingsOrInventoryMissing")} <a href="#settings">{t("dashboard.setup.openCharacterSettings")}</a>{status && <Button variant="secondary" onClick={() => setSetupCharacter(viewedCatalogEntry.name)}>{t("dashboard.setup.configureCharacter")}</Button>}</StateMessage>}
    {!liveLocked && setupCharacter && status && catalog && <CharacterSetupWizard character={setupCharacter} catalog={catalog} status={status} mode="dashboard" onChanged={onRefresh} />}

    {!liveLocked && startFailureText && <StateMessage kind="error" title={t("dashboard.setup.farmingStartFailed")}>{startFailureText}</StateMessage>}
    {!liveLocked && queueWarning && <StateMessage kind="error" title={t("dashboard.setup.queueNotice")}>{queueWarning}</StateMessage>}
    {!liveLocked && inputNotReady && !startFailureText && <StateMessage kind="error" title={t("dashboard.setup.inputNotReady")}>{t("dashboard.setup.inputNotReadyDetail")}</StateMessage>}
    {routeWorkflowBusy && <StateMessage kind="error" title={t("dashboard.setup.routeWorkflowActive")}>{t("dashboard.setup.routeWorkflowActiveDetail")}</StateMessage>}
    <HarvestJobsPanel />
    <LootCollectionPanel />
    <RuneStashPanel stash={runeStash} />

    {!liveLocked && <DashboardStats refreshKey={props.historyRefreshKey} character={character} difficulty={props.difficulty} runNames={Object.fromEntries((catalog?.runs ?? selectionRuns ?? []).map((run) => [run.run_id, dashboardRunName(run.run_id, t)]))} farming={<FarmingPanel
        status={status}
        character={character}
        difficulty={props.difficulty}
        queue={configuredQueue}
        runs={selectionRuns}
        expectedClass={viewedCatalogEntry?.expected_class}
        startLocked={queueStartLocked}
        commandPending={commandPending}
        onStart={onStartQueue}
      />} />}
  </div>;
}
