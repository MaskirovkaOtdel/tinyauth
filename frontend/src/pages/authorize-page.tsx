import { useUserContext } from "@/context/user-context";
import {useMutation} from "@tanstack/react-query";
import { Navigate, useNavigate } from "react-router";
import { useLocation } from "react-router";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardFooter,
  CardContent,
} from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { useApi } from "@/lib/hooks/api";
import { toast } from "sonner";
import { useTranslation } from "react-i18next";
import { TFunction } from "i18next";
import { Mail, MapPin, Phone, Shield, User, Users } from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  searchParamsFromObject,
  useScreenParams,
} from "@/lib/hooks/screen-params";
import {useEffect, useState} from "react";
import { z } from "zod";

type Scope = {
  id: string;
  name: string;
  description: string;
  icon: React.ReactNode;
};

const skipConsentResponseSchema = z.object({
  skipConsent: z.boolean(),
  clientName: z.string(),
  scopes: z.array(z.string()).nullable(),
});

type TicketInfo = {
  clientName: string;
  scopes: string[];
};

const scopeMapIconProps = {
  className: "stroke-muted-foreground stroke-[1.75] h-4",
};

const createScopeMap = (t: TFunction<"translation", undefined>): Scope[] => {
  return [
    {
      id: "openid",
      name: t("openidScopeName"),
      description: t("openidScopeDescription"),
      icon: <Shield {...scopeMapIconProps} />,
    },
    {
      id: "email",
      name: t("emailScopeName"),
      description: t("emailScopeDescription"),
      icon: <Mail {...scopeMapIconProps} />,
    },
    {
      id: "profile",
      name: t("profileScopeName"),
      description: t("profileScopeDescription"),
      icon: <User {...scopeMapIconProps} />,
    },
    {
      id: "groups",
      name: t("groupsScopeName"),
      description: t("groupsScopeDescription"),
      icon: <Users {...scopeMapIconProps} />,
    },
    {
      id: "phone",
      name: t("phoneScopeName"),
      description: t("phoneScopeDescription"),
      icon: <Phone {...scopeMapIconProps} />,
    },
    {
      id: "address",
      name: t("addressScopeName"),
      description: t("addressScopeDescription"),
      icon: <MapPin {...scopeMapIconProps} />,
    },
  ];
};

export const AuthorizePage = () => {
  const api = useApi();
  const { auth } = useUserContext();
  const { search } = useLocation();
  const { t } = useTranslation();
  const navigate = useNavigate();
  const scopeMap = createScopeMap(t);

  const searchParams = new URLSearchParams(search);
  const screenParams = useScreenParams(searchParams);
  const isOidc = screenParams.login_for === "oidc";
  const compiledParams = (() => {
    const params = searchParamsFromObject(screenParams).toString();
    if (params.length > 0) {
      return `?${params}`;
    }
    return "";
  })();
  const [autoAuthorize, setAutoAuthorize] = useState(false);
  const [skipConsentChecked, setSkipConsentChecked] = useState(false);
  const [ticketInfo, setTicketInfo] = useState<TicketInfo | null>(null);
  const [ticketInfoError, setTicketInfoError] = useState(false);

  const { mutate: authorizeMutate, isPending: authorizePending } = useMutation({
    mutationFn: () => {
      return api.post("oidc/authorize-complete", {
        ticket: screenParams.oidc_ticket,
      });
    },
    mutationKey: ["authorize", screenParams.oidc_ticket],
    onSuccess: (data) => {
      toast.info(t("authorizeSuccessTitle"), {
        description: t("authorizeSuccessSubtitle"),
      });
      window.location.replace(data.data.redirect_uri);
    },
    onError: (error) => {
      window.location.replace(
        `/error?error=${encodeURIComponent(error.message)}`,
      );
    },
  });

  useEffect(() => {
    let active = true;
    const controller = new AbortController();

    const checkSkipConsent = async () => {
      try {
        const res = await api.get("oidc/skip-consent", {
          params: { oidc_ticket: screenParams.oidc_ticket ?? "" },
          signal: controller.signal,
        });
        const parsed = skipConsentResponseSchema.safeParse(res.data);
        if (!active) return;
        if (!parsed.success || parsed.data.scopes === null) {
          // The server could not resolve the ticket, so there are no
          // trustworthy client details to consent to.
          setTicketInfoError(true);
          return;
        }
        setTicketInfo({
          clientName: parsed.data.clientName,
          scopes: parsed.data.scopes,
        });
        if (!parsed.data.skipConsent) return;
        setAutoAuthorize(true);
        authorizeMutate();
      } catch {
        // Any failure (including abort) leaves the page without
        // server-verified client details, so consent cannot proceed.
        if (active) setTicketInfoError(true);
      } finally {
        if (active) setSkipConsentChecked(true);
      }
    };

    checkSkipConsent();

    return () => {
      active = false;
      controller.abort();
    };
  }, [api, authorizeMutate, screenParams.oidc_ticket]);

  if (!isOidc || !screenParams.oidc_ticket) {
    return (
      <Navigate
        to={`/error?error=${encodeURIComponent(t("authorizeErrorInvalidParams"))}`}
        replace
      />
    );
  }

  if (!auth.authenticated || screenParams.oidc_prompt === "login") {
    return <Navigate to={`/login${compiledParams}`} replace />;
  }

  if (ticketInfoError) {
    return (
      <Navigate
        to={`/error?error=${encodeURIComponent(t("authorizeErrorClientInfo"))}`}
        replace
      />
    );
  }

  if (!ticketInfo) {
    return (
      <Card>
        <CardHeader className="mb-2">
          <div className="flex flex-col gap-3 items-center justify-center text-center">
            <CardTitle className="text-xl">
              {t("authorizeLoadingTitle")}
            </CardTitle>
            <CardDescription className="text-sm max-w-sm">
              {t("authorizeLoadingSubtitle")}
            </CardDescription>
          </div>
        </CardHeader>
      </Card>
    );
  }

  const scopes = ticketInfo.scopes;

  return (
    <Card>
      <CardHeader className="mb-2">
        <div className="flex flex-col gap-3 items-center justify-center text-center">
          <div className="bg-accent-foreground box-content text-muted text-xl font-bold font-sans rounded-lg size-8 p-2 flex items-center justify-center">
            {ticketInfo.clientName ? ticketInfo.clientName.slice(0, 1) : "U"}
          </div>
          <CardTitle className="text-xl">
            {t("authorizeCardTitle", {
              app: ticketInfo.clientName || "Unknown",
            })}
          </CardTitle>
          <CardDescription className="text-sm max-w-sm">
            {scopes.includes("openid")
              ? t("authorizeSubtitle")
              : t("authorizeSubtitleOAuth")}
          </CardDescription>
        </div>
      </CardHeader>
      {scopes.length > 0 && (
        <CardContent className="mb-2">
          <div className="flex flex-wrap gap-2 items-center justify-center">
            {scopes.map((id) => {
              const scope = scopeMap.find((s) => s.id === id) ?? {
                id,
                name: id,
                description: id,
                icon: <Shield {...scopeMapIconProps} />,
              };
              return (
                <Tooltip key={scope.id}>
                  <TooltipTrigger className="flex flex-row justify-center items-center gap-1 rounded-full bg-secondary font-light pl-2 pr-4 py-1 border-border border">
                    <div>{scope.icon}</div>
                    <div className="text-sm text-accent-foreground">
                      {scope.name}
                    </div>
                  </TooltipTrigger>
                  <TooltipContent>{scope.description}</TooltipContent>
                </Tooltip>
              );
            })}
          </div>
        </CardContent>
      )}
      <CardFooter className="flex flex-col items-stretch gap-3">
        <Button
          onClick={() => authorizeMutate()}
          loading={authorizePending || autoAuthorize || !skipConsentChecked}
        >
          {t("authorizeTitle")}
        </Button>
        <Button
          onClick={() => navigate(`/logout${compiledParams}`)}
          disabled={authorizePending || autoAuthorize}
          variant="outline"
        >
          {t("cancelTitle")}
        </Button>
      </CardFooter>
    </Card>
  );
};
