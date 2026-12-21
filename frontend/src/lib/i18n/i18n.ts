import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import LanguageDetector from "i18next-browser-languagedetector";
import resourcesToBackend from "i18next-resources-to-backend";
import { languages } from "./locales";

// Regional variants of a supported language (for example de-AT or en-GB)
// resolve to the full locale that exists for that language, preferring an
// exact match when there is one. Returns undefined when nothing matches so
// detection can fall back as usual.
const resolveSupportedLanguage = (language: string): string | undefined => {
  const supported = Object.keys(languages);
  if (supported.includes(language)) return language;

  const base = language.split("-")[0];
  const sameLanguage = supported.filter(
    (lng) => lng === base || lng.startsWith(`${base}-`),
  );
  if (sameLanguage.length === 0) return undefined;

  return (
    sameLanguage.find((lng) => lng.endsWith(`-${base.toUpperCase()}`)) ??
    sameLanguage[0]
  );
};

const detector = new LanguageDetector();
detector.addDetector({
  name: "supportedRegionalVariant",
  lookup: () => {
    for (const language of navigator.languages ?? [navigator.language]) {
      const resolved = language
        ? resolveSupportedLanguage(language)
        : undefined;
      if (resolved) return resolved;
    }

    return undefined;
  },
});

i18n
  .use(detector)
  .use(initReactI18next)
  .use(
    resourcesToBackend(
      (language: string) => import(`./locales/${language}.json`),
    ),
  )
  .init({
    fallbackLng: "en",
    debug: import.meta.env.MODE === "development",
    supportedLngs: [...Object.keys(languages), "en"],
    nonExplicitSupportedLngs: true,
    load: "currentOnly",
    detection: {
      order: [
        "supportedRegionalVariant",
        "querystring",
        "localStorage",
        "navigator",
      ],
      lookupLocalStorage: "tinyauth-lang",
    },
  });

export default i18n;
