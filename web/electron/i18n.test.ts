// @vitest-environment node

import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { beforeAll, describe, expect, it } from "vitest";
import { createDesktopTranslator, desktopDialogText, desktopNotificationText, desktopRecoveryText, desktopTrayText, loadDesktopEnglish, type DesktopTranslator } from "./i18n.js";

let english: DesktopTranslator;

beforeAll(async () => {
  const moduleDirectory = dirname(fileURLToPath(import.meta.url));
  english = await loadDesktopEnglish(join(moduleDirectory, "..", "src", "i18n", "locales"));
});

describe("Desktop-i18n", () => {
  it("übersetzt nur den Desktop-Namespace und interpoliert primitive Werte", () => {
    const translator = createDesktopTranslator({ desktop: { greeting: "Hello {{name}}: {{count}}" } });
    expect(translator.t("desktop.greeting", { name: "Deckard", count: 2 })).toBe("Hello Deckard: 2");
    expect(() => translator.t("app.title")).toThrow("outside the desktop namespace");
    expect(() => translator.t("desktop.missing")).toThrow("missing");
  });

  it("shows English tray labels", () => {
    expect(desktopTrayText(english, "running")).toMatchObject({ open: "Open", status: "Status: Session running", quit: "Quit" });
  });

  it("shows English notifications", () => {
    expect(desktopNotificationText(english, "session_completed").title).toBe("Session complete");
    expect(desktopNotificationText(english, "update_available").title).toBe("New version available");
  });

  it("shows English dialog buttons", () => {
    expect(desktopDialogText(english, "confirm_quit").buttons).toEqual(["Quit", "Cancel"]);
  });

  it("shows English recovery text", () => {
    expect(desktopRecoveryText(english, "core_handshake_timeout", 1)).toEqual({
      title: "Core recovery required",
      body: "The local Core did not respond in time. Automatic restarts: 1. No further bot actions were started.",
    });
  });
});
