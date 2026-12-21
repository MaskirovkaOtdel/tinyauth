import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router";

// The error page sits on the trusted auth origin, so it must never
// reflect free text from the query string: anyone could craft a link
// that puts attacker-chosen "official" wording in front of a user.
// Callers pass a short code instead and only these known codes render,
// each mapped to a translated message. Unknown or missing codes fall
// back to the generic subtitle.
const errorMessages: Record<string, string> = {
  invalid_params: "authorizeErrorInvalidParams",
  authorize_failed: "authorizeErrorFailed",
};

export const ErrorPage = () => {
  const { t } = useTranslation();
  const { search } = useLocation();
  const searchParams = new URLSearchParams(search);
  const error = searchParams.get("error") || "";
  const messageKey = errorMessages[error];

  return (
    <Card>
      <CardHeader className="gap-1.5">
        <CardTitle className="text-xl">{t("errorTitle")}</CardTitle>
        <CardDescription className="flex flex-col gap-3">
          {messageKey ? (
            <>
              <p>{t("errorSubtitleInfo")}</p>
              <p>{t(messageKey)}</p>
            </>
          ) : (
            <>
              <p>{t("errorSubtitle")}</p>
            </>
          )}
        </CardDescription>
      </CardHeader>
    </Card>
  );
};
