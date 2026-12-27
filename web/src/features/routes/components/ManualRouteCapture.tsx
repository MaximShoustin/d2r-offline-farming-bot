import { useEffect, useRef, useState } from "react";
import { getGameFeed } from "../../../api/client";

type Point = { x: number; y: number };
type Segment = "kurast-docks" | "lower-kurast";
type Capture = {
  segment: Segment;
  mapSeed: number;
  playerUnit: number;
  started: number;
  points: Point[];
  waypoint?: Point;
  chests: Array<Point & { objectId: number; pointIndex: number }>;
};

const area = { "kurast-docks": 75, "lower-kurast": 79 };
const chestCount = 6;
const nearby = (point: Point, target: Point, distance: number) => Math.hypot(point.x - target.x, point.y - target.y) <= distance;

function readSample(snapshot: Awaited<ReturnType<typeof getGameFeed>>["snapshot"], segment: Segment) {
  const identity = snapshot?.Identity as { CharacterName?: string; MapSeedValid?: boolean; MapSeed?: number; DifficultyOK?: boolean; Difficulty?: number } | undefined;
  const ui = snapshot?.UI as { WaypointOpen?: boolean } | undefined;
  const age = Date.now() - Date.parse(String(snapshot?.At));
  if (snapshot?.Valid !== true || snapshot.AreaID !== area[segment] || !(age >= -1000 && age <= 3000)
    || identity?.CharacterName?.toLowerCase() !== "klara" || identity.MapSeedValid !== true
    || typeof identity.MapSeed !== "number" || (identity.DifficultyOK && identity.Difficulty !== 2)
    || typeof snapshot.PlayerUnitID !== "number" || snapshot.PlayerUnitID === 0
    || typeof snapshot.PosX !== "number" || typeof snapshot.PosY !== "number") return null;
  const objects = (snapshot.Objects as Array<{ TxtFileNo: number; PosX: number; PosY: number }> | undefined) ?? [];
  return { point: { x: snapshot.PosX, y: snapshot.PosY }, mapSeed: identity.MapSeed, playerUnit: snapshot.PlayerUnitID, waypointOpen: ui?.WaypointOpen === true, objects };
}

export function ManualRouteCapture() {
  const [segment, setSegment] = useState<Segment>("kurast-docks");
  const [hell, setHell] = useState(false);
  const [active, setActive] = useState(false);
  const [count, setCount] = useState(0);
  const [marked, setMarked] = useState(0);
  const [message, setMessage] = useState("");
  const session = useRef<Capture | null>(null);
  const controller = useRef<AbortController | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  function stop(note: string) {
    controller.current?.abort();
    clearTimeout(timer.current);
    session.current = null;
    setActive(false);
    setMessage(note);
  }

  useEffect(() => () => {
    controller.current?.abort();
    clearTimeout(timer.current);
  }, []);

  async function sample(signal: AbortSignal) {
    const feed = await getGameFeed(signal);
    return readSample(feed.snapshot, segment);
  }

  function append(capture: Capture, point: Point) {
    const last = capture.points.at(-1);
    if (last?.x !== point.x || last.y !== point.y) capture.points.push(point);
    setCount(capture.points.length);
  }

  const matches = (capture: Capture, next: NonNullable<Awaited<ReturnType<typeof sample>>>) =>
    capture.mapSeed === next.mapSeed && capture.playerUnit === next.playerUnit;

  async function start() {
    if (active || !hell) return;
    const request = new AbortController();
    controller.current = request;
    setActive(true);
    setCount(0);
    setMarked(0);
    setMessage("Checking the live starting position.");
    try {
      const first = await sample(request.signal);
      if (request.signal.aborted) return;
      const waypoint = first?.objects.find((object) =>
        object.TxtFileNo === 237 && nearby(first.point, { x: object.PosX, y: object.PosY }, 7));
      if (!first || (segment === "lower-kurast" && (!waypoint || first.waypointOpen))) {
        stop("Start with Klara in the chosen area. For Lower Kurast, stand at the waypoint.");
        return;
      }
      const capture: Capture = {
        segment, mapSeed: first.mapSeed, playerUnit: first.playerUnit, started: Date.now(),
        points: [first.point], waypoint: waypoint && { x: waypoint.PosX, y: waypoint.PosY }, chests: [],
      };
      session.current = capture;
      setCount(1);
      setMessage("Recording your movement.");
      async function poll() {
        try {
          const next = await sample(request.signal);
          if (request.signal.aborted) return;
          if (Date.now() - capture.started >= 5 * 60_000 || !next || !matches(capture, next)) {
            stop("Capture stopped because the game state changed, the live reading was lost, or five minutes elapsed.");
            return;
          }
          append(capture, next.point);
          timer.current = setTimeout(() => void poll(), 250);
        } catch {
          if (!request.signal.aborted) stop("Capture stopped because the live feed is unavailable.");
        }
      }
      timer.current = setTimeout(() => void poll(), 250);
    } catch {
      if (!request.signal.aborted) stop("Could not read the live starting position.");
    }
  }

  async function markChest() {
    const capture = session.current;
    const signal = controller.current?.signal;
    if (!capture || capture.segment !== "lower-kurast" || !signal || signal.aborted || capture.chests.length >= chestCount) return;
    try {
      const next = await sample(signal);
      if (signal.aborted || capture.chests.length >= chestCount) return;
      if (!next || !matches(capture, next)) {
        stop("Capture stopped because the game state changed or the live reading was lost.");
        return;
      }
      const nearbyChests = next.objects
        .filter((object) => object.TxtFileNo === 181 || object.TxtFileNo === 183)
        .map((object) => ({ x: object.PosX, y: object.PosY, objectId: object.TxtFileNo }))
        .map((chest) => ({ chest, distance: Math.hypot(chest.x - next.point.x, chest.y - next.point.y) }))
        .filter(({ distance }) => distance <= 7)
        .sort((a, b) => a.distance - b.distance);
      const closest = nearbyChests[0];
      if (!closest || nearbyChests[1]?.distance === closest.distance ||
        capture.chests.some((chest) => chest.x === closest.chest.x && chest.y === closest.chest.y)) {
        setMessage("Stand closer to the next unmarked superchest and try again.");
        return;
      }
      append(capture, next.point);
      if (capture.chests.at(-1)?.pointIndex === capture.points.length - 1) {
        setMessage("Move to a distinct stop beside the next chest before marking it.");
        return;
      }
      capture.chests.push({ ...closest.chest, pointIndex: capture.points.length - 1 });
      setMarked(capture.chests.length);
      setMessage(`Marked chest #${capture.chests.length}.`);
    } catch {
      if (!signal.aborted) setMessage("Could not read the live chest position.");
    }
  }

  async function finish() {
    const capture = session.current;
    const signal = controller.current?.signal;
    if (!capture || !signal || signal.aborted) return;
    try {
      const last = await sample(signal);
      if (signal.aborted) return;
      if (!last || !matches(capture, last)) {
        stop("Capture stopped because the game state changed or the live reading was lost.");
        return;
      }
      append(capture, last.point);
      const lastChest = capture.chests.at(-1);
      const reachedEnd = segment === "kurast-docks" ? last.waypointOpen
        : capture.chests.length === chestCount && !!lastChest && nearby(last.point, lastChest, 7);
      if (capture.points.length < 2 || !reachedEnd) {
        setMessage(segment === "kurast-docks" ? "Open the Kurast Docks waypoint before finishing."
          : capture.chests.length < chestCount ? `Mark chest #${capture.chests.length + 1} before finishing.` : "Finish next to chest #6.");
        return;
      }
      const draft = {
        character: "Klara", difficulty: "hell", difficulty_source: "operator", game_version: "3.4.95032",
        segment, area_id: area[segment], map_seed: capture.mapSeed, movement: segment === "kurast-docks" ? "walk" : "teleport",
        captured_at: new Date().toISOString(), points: capture.points,
        ...(capture.segment === "lower-kurast" && { waypoint: capture.waypoint, chests: capture.chests }),
      };
      const url = URL.createObjectURL(new Blob([JSON.stringify(draft, null, 2)], { type: "application/json" }));
      const link = document.createElement("a");
      link.href = url;
      link.download = capture.waypoint
        ? `klara-hell-${segment}-${capture.waypoint.x}-${capture.waypoint.y}-capture.json`
        : `klara-hell-${segment}-capture.json`;
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      stop("Capture exported as a draft file for review.");
    } catch {
      if (!signal.aborted) stop("Could not finish the capture.");
    }
  }

  return <section className="route-panel" aria-label="Manual route capture">
    <h2>Manual route capture</h2>
    <label>Segment <select value={segment} disabled={active} onChange={(event) => setSegment(event.target.value as Segment)}>
      <option value="kurast-docks">Kurast Docks · Walk to waypoint</option>
      <option value="lower-kurast">Lower Kurast · Teleport through both campfires</option>
    </select></label>
    <p>{segment === "kurast-docks" ? "Start at Klara’s spawn, walk past the private stash, and open the waypoint before finishing." : "Cast Frozen Armor with F5, start at the waypoint, and stop next to each chest in order. Finish at chest #6."}</p>
    <label><input type="checkbox" checked={hell} disabled={active} onChange={(event) => setHell(event.target.checked)} /> Klara is in an offline Hell game</label>
    <div className="modal-actions">
      <button type="button" disabled={active || !hell} onClick={() => void start()}>Start capture</button>
      {segment === "lower-kurast" && <button type="button" disabled={!active || marked >= chestCount} onClick={() => void markChest()}>Mark nearest chest</button>}
      <button type="button" disabled={!active || count < 1} onClick={() => void finish()}>Finish and export draft</button>
      <button type="button" disabled={!active} onClick={() => stop("Capture cancelled.")}>Cancel capture</button>
    </div>
    {message && <p role="status">{message}{active && count > 0 ? ` Points captured: ${count}` : ""}
      {active && session.current?.segment === "lower-kurast" ? ` · Chest stops captured: ${marked}/${chestCount}` : ""}</p>}
  </section>;
}
