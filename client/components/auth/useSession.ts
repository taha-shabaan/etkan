"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, detectAcademySlug, type MeResponse } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

export function useSession() {
  const queryClient = useQueryClient();
  const [slug] = useState<string | null>(() => detectAcademySlug());

  const meQuery = useQuery<MeResponse>({
    queryKey: queryKeys.me(slug),
    queryFn: () => api.getMe(slug),
    enabled: Boolean(slug),
    retry: false,
    staleTime: 30_000,
  });

  const logoutMutation = useMutation({
    mutationFn: () => api.logout(slug),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: queryKeys.me(slug) });
      queryClient.invalidateQueries();
    },
  });

  const me = meQuery.data ?? null;
  const permissions = new Set(me?.permissions ?? []);
  const roles = new Set(me?.roles ?? []);

  return {
    slug,
    me,
    isAuthenticated: Boolean(me),
    isLoading: Boolean(slug) && meQuery.isLoading,
    hasPermission: (perm: string) => permissions.has(perm),
    hasRole: (role: string) => roles.has(role),
    isOwner: roles.has("owner"),
    logout: () => logoutMutation.mutateAsync(),
  };
}
