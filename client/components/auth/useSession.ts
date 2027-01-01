"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type MeResponse } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { useAcademySlug } from "./useAcademySlug";

export function useSession() {
  const queryClient = useQueryClient();
  const { activeSlug: slug } = useAcademySlug();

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

  const rawMe = meQuery.data;
  const me = rawMe && rawMe.user && Array.isArray(rawMe.roles) ? rawMe : null;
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
