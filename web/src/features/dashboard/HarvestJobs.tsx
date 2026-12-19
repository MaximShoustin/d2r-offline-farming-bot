import { useEffect, useRef, useState, type FormEvent } from "react";
import { changeHarvestJob, saveHarvestJob } from "../../api/client";
import { ApiError, getHarvestJobs, type HarvestJobDTO } from "../../api/generated";
import "./harvest-jobs.css";
import { RuneLoot } from "./RuneIcons";

function jobError(error: unknown): string {
  if (error instanceof ApiError && typeof error.params.reason === "string") return error.params.reason;
  return "The job request could not be completed. Try again.";
}

function useHarvestJobs() {
  const [jobs, setJobs] = useState<HarvestJobDTO[]>();
  const [revision, setRevision] = useState(0);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      try {
        const next = await getHarvestJobs(controller.signal);
        if (!controller.signal.aborted) {
          setJobs(next);
          setError("");
        }
      } catch (failure) {
        if (!controller.signal.aborted) {
          setError(failure instanceof ApiError && failure.status === 503 ? "" : jobError(failure));
        }
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(() => void refresh(), 500);
      }
    }
    void refresh();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [revision]);
  return { jobs, error, refresh: () => setRevision(value => value + 1) };
}

function isActive(job: HarvestJobDTO) {
  return job.state === "countdown" || job.state === "running";
}

/** HarvestJobsPanel manages saved Lower Kurast jobs from the Dashboard. */
export function HarvestJobsPanel() {
  const { jobs, error, refresh } = useHarvestJobs();
  const dialog = useRef<HTMLDialogElement>(null);
  const [notice, setNotice] = useState("");
  const [formError, setFormError] = useState("");
  const [pending, setPending] = useState(false);
  const [editing, setEditing] = useState<HarvestJobDTO>();
  if (!jobs && !error) return null;
  const active = jobs?.some(isActive);

  function openJob(job?: HarvestJobDTO) {
    setEditing(job);
    setFormError("");
    dialog.current?.querySelector("form")?.reset();
    dialog.current?.showModal();
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const form = new FormData(event.currentTarget);
    const formElement = event.currentTarget;
    setPending(true);
    setFormError("");
    try {
      await saveHarvestJob(String(form.get("title") ?? ""), Number(form.get("attempts")), editing?.id);
      formElement.reset();
      dialog.current?.close();
      refresh();
    } catch (failure) {
      setFormError(jobError(failure));
    } finally {
      setPending(false);
    }
  }

  async function control(id: string, action: "start" | "stop") {
    setPending(true);
    setNotice("");
    try {
      await changeHarvestJob(id, action);
      refresh();
    } catch (failure) {
      setNotice(jobError(failure));
    } finally {
      setPending(false);
    }
  }

  return <section className="dashboard-panel harvest-jobs" aria-labelledby="harvest-jobs-title">
    <div className="dashboard-panel-heading">
      <h2 id="harvest-jobs-title">Jobs</h2>
      {jobs && <button className="button" type="button" onClick={() => openJob()}>Add job</button>}
    </div>
    {(error || notice) && <p role="alert">{error || notice}</p>}
    {jobs?.length === 0 && <p>No jobs yet.</p>}
    {jobs && jobs.length > 0 && <ul className="harvest-job-list">{jobs.filter(job => !job.archived).map(job => {
      const completed = job.results.filter(attempt => !attempt.reason).length;
      const seconds = job.countdown_deadline ? Math.max(0, Math.ceil((Date.parse(job.countdown_deadline) - Date.now()) / 1000)) : 0;
      return <li key={job.id}>
        <div>
          <strong>{job.title}</strong>
          <small>Lower Kurast · {job.attempts} {job.attempts === 1 ? "attempt" : "attempts"}</small>
          {job.state === "countdown" && <p role="status">Focus D2R · starting in {seconds}s</p>}
          {job.state === "running" && <p>{job.results.length}/{job.attempts} attempts · {completed} completed · {job.results.length - completed} failed</p>}
          {job.state === "ready" && job.reason && <p role="status">{job.reason}</p>}
        </div>
        {!isActive(job) && <div className="harvest-job-actions">
          <button className="button" type="button" disabled={pending} onClick={() => openJob(job)}>Edit</button>
          <button className="button" type="button" disabled={active || pending} onClick={() => void control(job.id, "start")}>Run</button>
        </div>}
        {isActive(job) && <button className="button" type="button" disabled={pending} onClick={() => void control(job.id, "stop")}>{job.state === "countdown" ? "Cancel" : "Stop"}</button>}
      </li>;
    })}</ul>}
    <dialog ref={dialog} className="harvest-job-dialog" aria-labelledby="add-harvest-job">
      <form key={editing?.id ?? "new"} onSubmit={save}>
        <h2 id="add-harvest-job">{editing ? "Edit job" : "Add job"}</h2>
        <label>Route<select name="route"><option value="lower-kurast">Lower Kurast</option></select></label>
        <label>Job title<input name="title" placeholder="Lower Kurast" defaultValue={editing?.title ?? ""} /></label>
        <label>Attempts<input name="attempts" type="number" min={1} step={1} defaultValue={editing?.attempts ?? 100} required /></label>
        {formError && <p role="alert">{formError}</p>}
        <div className="harvest-job-actions">
          <button className="button" type="button" disabled={pending} onClick={() => dialog.current?.close()}>Cancel</button>
          <button className="button" type="submit" disabled={pending}>Save</button>
        </div>
      </form>
    </dialog>
  </section>;
}

/** HarvestJobHistory shows completed and partial job results inside History. */
export function HarvestJobHistory() {
  const { jobs, error } = useHarvestJobs();
  const history = jobs?.filter(job => job.finished_at || job.results.length > 0);
  if (!history?.length && !error) return null;
  return <section className="dashboard-panel harvest-jobs" aria-labelledby="harvest-history-title">
    <h2 id="harvest-history-title">Job history</h2>
    {error && <p role="alert">{error}</p>}
    {history?.sort((a, b) => (b.finished_at ?? b.started_at ?? "").localeCompare(a.finished_at ?? a.started_at ?? "")).map(job => {
      const results = job.results;
      const completed = results.filter(attempt => !attempt.reason).length;
      const started = job.started_at ? new Date(job.started_at) : undefined;
      const elapsed = started && job.finished_at
        ? Math.max(0, Math.floor((Date.parse(job.finished_at) - started.getTime()) / 1000))
        : undefined;
      const duration = elapsed === undefined ? "" : [
        elapsed >= 3600 ? `${Math.floor(elapsed / 3600)}h` : "",
        elapsed >= 60 ? `${Math.floor(elapsed / 60) % 60}m` : "",
        `${elapsed % 60}s`,
      ].filter(Boolean).join(" ");
      return <details key={job.id}>
        <summary>{job.title} · {results.length}/{job.attempts} attempts · {job.state}{started && <> · <time dateTime={job.started_at}>{started.toLocaleString()}</time></>}{duration && ` · ${duration}`}</summary>
        {job.started_at && <p>Started {new Date(job.started_at).toLocaleString()}{job.finished_at && ` · Finished ${new Date(job.finished_at).toLocaleString()}`}</p>}
        <p>{completed} completed · {results.length - completed} failed · {Math.round(results.reduce((total, attempt) => total + attempt.seconds, 0))} seconds</p>
        <p>{results.reduce((total, attempt) => total + attempt.chests, 0)} chests · {results.reduce((total, attempt) => total + attempt.keys, 0)} keys</p>
        <p>Runes picked up: <RuneLoot names={results.flatMap(attempt => attempt.runes ?? [])} /></p>
        <p>Verified deposits: <RuneLoot names={results.flatMap(attempt => attempt.deposits ?? [])} /></p>
        {job.reason && <p>{job.reason}</p>}
        <ol className="harvest-attempt-list">{results.map(attempt => <li key={attempt.number}><strong>#{attempt.number}</strong>{" "}{attempt.chests} chests · {attempt.keys} keys · {attempt.seconds.toFixed(1)}s · {attempt.reason || "Completed"}{attempt.recovered ? " · Recovered" : ""}{!!attempt.runes?.length && <> · Picked up <RuneLoot names={attempt.runes} /></>}{!!attempt.deposits?.length && <> · Deposited <RuneLoot names={attempt.deposits} /></>}</li>)}</ol>
      </details>;
    })}
  </section>;
}
