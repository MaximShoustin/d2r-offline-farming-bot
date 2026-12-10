import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app/App";
import { initializeI18n } from "./i18n";

async function startRenderer(): Promise<void> {
  await initializeI18n();
  createRoot(document.getElementById("root")!).render(<StrictMode><App /></StrictMode>);
}

void startRenderer();
