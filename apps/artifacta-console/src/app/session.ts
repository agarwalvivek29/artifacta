import { useQuery } from "@tanstack/react-query";
import { getMe } from "../api/artifacts";
import { ApiError } from "../api/client";
import { getConsoleConfig } from "../api/console";

/** The signed-in user, or null when the server says 401 (show sign-in). */
export function useMe() {
  return useQuery({
    queryKey: ["me"],
    queryFn: async () => {
      try {
        return await getMe();
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) return null;
        throw e;
      }
    },
    staleTime: 60_000,
    retry: false,
  });
}

export function useConfig() {
  return useQuery({
    queryKey: ["config"],
    queryFn: getConsoleConfig,
    staleTime: Infinity,
  });
}
