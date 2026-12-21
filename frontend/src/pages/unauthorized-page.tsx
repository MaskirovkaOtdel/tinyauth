import { Button } from "@/components/ui/button";
import {
  Card,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { Navigate, useLocation, useNavigate } from "react-router";

export const UnauthorizedPage = () => {
  const { search } = useLocation();
  const { t } = useTranslation();
  const navigate = useNavigate();

  const [loading, setLoading] = useState(false);

  const searchParams = new URLSearchParams(search);
  // These values normally come from the backend redirect, but the URL is
  // on the trusted auth origin and anyone can craft one, so strip angle
  // brackets and control characters and cap the length before the
  // values are interpolated into the message.
  const cleanParam = (value: string | null, maxLength: number) =>
    value
      ? [...value]
          .filter((ch) => {
            const code = ch.codePointAt(0) ?? 0;
            return code > 0x1f && code !== 0x7f && ch !== "<" && ch !== ">";
          })
          .join("")
          .slice(0, maxLength)
      : null;
  const username = cleanParam(searchParams.get("username"), 64);
  const resource = cleanParam(searchParams.get("resource"), 128);
  const groupErr = searchParams.get("groupErr");
  const ip = cleanParam(searchParams.get("ip"), 45);

  const handleRedirect = () => {
    setLoading(true);
    navigate("/login");
  };

  if (!username && !ip) {
    return <Navigate to="/" />;
  }

  let i18nKey = "unauthorizedLoginSubtitle";

  if (resource) {
    i18nKey = "unauthorizedResourceSubtitle";
  }

  if (groupErr === "true") {
    i18nKey = "unauthorizedGroupsSubtitle";
  }

  if (ip) {
    i18nKey = "unauthorizedIpSubtitle";
  }

  return (
    <Card>
      <CardHeader className="gap-1.5">
        <CardTitle className="text-xl">{t("unauthorizedTitle")}</CardTitle>
        <CardDescription>
          <Trans
            i18nKey={i18nKey}
            t={t}
            components={{
              code: <code />,
            }}
            values={{
              username,
              resource,
              ip,
            }}
          />
        </CardDescription>
      </CardHeader>
      <CardFooter>
        <Button
          variant="outline"
          className="w-full"
          onClick={handleRedirect}
          loading={loading}
        >
          {t("unauthorizedButton")}
        </Button>
      </CardFooter>
    </Card>
  );
};
