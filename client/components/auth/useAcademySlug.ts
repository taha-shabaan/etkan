"use client";

import { useSyncExternalStore } from "react";
import { useSearchParams } from "next/navigation";
import { detectHostAcademySlug } from "@/lib/api";

const emptySubscribe = () => () => {};

/**
 * Hydration-safe Academy slug resolver.
 * Uses URL ?academy= on both SSR and client, and safely reads subdomain Host only on client.
 */
export function useAcademySlug(): {
  querySlug: string | null;
  hostSlug: string | null;
  activeSlug: string | null;
} {
  const searchParams = useSearchParams();
  const querySlug = searchParams.get("academy")?.trim().toLowerCase() || null;
  const hostSlug = useSyncExternalStore(
    emptySubscribe,
    () => detectHostAcademySlug(),
    () => null
  );
  return {
    querySlug,
    hostSlug,
    activeSlug: querySlug ?? hostSlug,
  };
}
