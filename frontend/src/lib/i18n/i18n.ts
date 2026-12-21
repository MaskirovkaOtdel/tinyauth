import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import { z } from "zod";
import LanguageDetector from "i18next-browser-languagedetector";
import resourcesToBackend from "i18next-resources-to-backend";

i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .use(
    resourcesToBackend(
      (language: string) => import(`./locales/${language}.json`),
    ),
  )
  .init({
    fallbackLng: "en",
    debug: import.meta.env.MODE === "development",
    nonExplicitSupportedLngs: true,
    load: "currentOnly",
    detection: {
      lookupLocalStorage: "tinyauth-lang",
    },
  });

z.config({
  customError: (iss) =>
    iss.input === undefined ? i18n.t("fieldRequired") : i18n.t("invalidInput"),
});

export default i18n;
