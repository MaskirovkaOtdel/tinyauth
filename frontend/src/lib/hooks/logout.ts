import { useApi } from "@/lib/hooks/api";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

// The logout page and the quick actions menu are mounted at the same time
// and both offer a logout action. They share this hook so a logout started
// from one place shows as pending in the other, the request itself runs at
// most once, and only one redirect timer is ever scheduled.
let pendingLogout: Promise<unknown> | null = null;
let redirectTimer: number | null = null;

export const useLogoutMutation = (redirectUrl: string) => {
  const api = useApi();
  const queryClient = useQueryClient();
  const { t } = useTranslation();
  const redirectUrlRef = useRef(redirectUrl);

  useEffect(() => {
    redirectUrlRef.current = redirectUrl;
  }, [redirectUrl]);

  const mutation = useMutation({
    mutationFn: () => {
      if (!pendingLogout) {
        pendingLogout = api
          .post("user/logout")
          .finally(() => (pendingLogout = null));
      }

      return pendingLogout;
    },
    mutationKey: ["logout"],
    onSuccess: () => {
      toast.success(t("logoutSuccessTitle"), {
        description: t("logoutSuccessSubtitle"),
      });

      if (redirectTimer === null) {
        redirectTimer = window.setTimeout(() => {
          redirectTimer = null;
          window.location.replace(redirectUrlRef.current);
        }, 500);
      }
    },
    onError: () => {
      toast.error(t("logoutFailTitle"), {
        description: t("logoutFailSubtitle"),
      });
    },
  });

  const isLogoutPending =
    queryClient.isMutating({ mutationKey: ["logout"] }) > 0;

  return { ...mutation, isLogoutPending };
};
