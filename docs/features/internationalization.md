# Englische Benutzeroberfläche

## Überblick

Desktop-App, Browseransicht und Windows-Installer verwenden Englisch. Der Go-Core übermittelt IDs, Statuscodes und strukturierte Parameter für die Darstellung.

## Ort im Code

- **Renderer:** `web/src/i18n/`
- **Englischer Katalog:** `web/src/i18n/locales/en.json`
- **D2R-Namen:** `web/src/i18n/generated/game.en.json`
- **Electron:** `web/electron/i18n.ts` und `web/electron/recovery.ts`
- **Desktop-Einstellungen:** `web/electron/desktop-settings.ts`
- **Installer:** `web/package.json` und `web/build/installer.nsh`

## Funktionalität

Der Renderer startet mit Englisch. Electron lädt denselben englischen Katalog für das Tray, native Dialoge, Benachrichtigungen und die Wiederherstellungsansicht. NSIS verwendet Englisch für Installation und Deinstallation.

Der Desktop-Store liest ältere Einstellungsdateien auch mit `language: "de"`. Er verwendet intern `"en"` und übernimmt vorhandene Fenster-, Autostart-, Onboarding- und Auswahlwerte. Beim nächsten Speichern schreibt er `language: "en"`.

## Abhängigkeiten

Die englischen Gebiets-, Skill- und Itemnamen stammen aus lokalen CASC-Extrakten. Deutsche Kataloge bleiben als Testdaten für vorhandene Renderer-Tests verfügbar. Produktionsbuilds verwenden die englischen Kataloge.

## Verwandte Features

- [Desktop-Betrieb und Einstellungen](desktop-operation.md)
- [Windows-Installer und lokale Releasepipeline](windows-packaging.md)

---
*Zuletzt aktualisiert: 10. Dezember 2026*
