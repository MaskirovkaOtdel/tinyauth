import { useAppContext } from "@/context/app-context";
import axios, { type InternalAxiosRequestConfig } from "axios";
import { useMemo } from "react";

// Replaying a request after a CSRF token rotation is only safe when the
// request can be sent twice without changing state a second time. A 403
// can also come from something other than the CSRF middleware (a proxy,
// a WAF, or a handler that already acted), so non-idempotent requests
// must surface the error instead of being silently submitted again.
const idempotentMethods = new Set(["get", "head", "options", "put", "delete"]);

type RetriableConfig = InternalAxiosRequestConfig & {
  csrfRetried?: boolean;
};

export const useApi = () => {
  const { app: { csrf }, refresh } = useAppContext();

  return useMemo(() => {
    const api = axios.create({
      baseURL: "/api/",
      allowAbsoluteUrls: false,
      headers: { "x-csrf-token": csrf },
    });

    api.interceptors.response.use(undefined, async (error: unknown) => {
      if (!axios.isAxiosError(error) || error.response?.status !== 403) {
        throw error;
      }

      const config = error.config as RetriableConfig | undefined;
      const method = config?.method?.toLowerCase() ?? "";
      if (!config || config.csrfRetried || !idempotentMethods.has(method)) {
        throw error;
      }

      const context = await refresh();
      if (!context || context.app.csrf === csrf) {
        throw error;
      }

      config.csrfRetried = true;
      config.headers.set("x-csrf-token", context.app.csrf);
      // Replay outside this interceptor so a second rejection reaches the caller.
      return axios.request(config);
    });

    return api;
  }, [csrf, refresh]);
};
