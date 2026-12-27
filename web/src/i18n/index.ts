import i18next, { createInstance, type i18n as I18nInstance } from "i18next";
import { initReactI18next } from "react-i18next";

import de from "./locales/de.json";
import en from "./locales/en.json";
import type { SupportedLanguage } from "./types";

export const defaultNS = "translation" as const;
const testResources = {
  de: { translation: de },
  en: { translation: en },
} as const;
export const resources = { en: { translation: en } } as const;

export const i18n = createInstance();

export async function initializeI18n(
  language: SupportedLanguage = "en",
  instance: I18nInstance = i18n,
): Promise<void> {
  const testing = import.meta.env.MODE === "test";
  const selectedLanguage = testing ? language : "en";
  if (instance.isInitialized) {
    await instance.changeLanguage(selectedLanguage);
    return;
  }

  const failOnMissingKey = testing;
  instance.use(initReactI18next);
  await instance.init({
    resources: testing ? testResources : resources,
    defaultNS,
    ns: [defaultNS],
    lng: selectedLanguage,
    fallbackLng: "en",
    supportedLngs: testing ? ["de", "en"] : ["en"],
    load: "languageOnly",
    initAsync: false,
    returnNull: false,
    saveMissing: failOnMissingKey,
    missingKeyHandler: failOnMissingKey
      ? (_languages, _namespace, key) => {
          throw new Error(`Fehlender Übersetzungsschlüssel: ${key}`);
        }
      : undefined,
    interpolation: { escapeValue: false },
    react: { useSuspense: false },
  });
  synchronizeDocument(instance);
}

export async function changeAppLanguage(language: SupportedLanguage): Promise<void> {
  await i18n.changeLanguage(language);
  synchronizeDocument(i18n);
}

function synchronizeDocument(instance: I18nInstance): void {
  if (typeof document === "undefined") return;
  document.documentElement.lang = instance.resolvedLanguage ?? "en";
  document.title = instance.t("app.title");
}

export { i18next };
