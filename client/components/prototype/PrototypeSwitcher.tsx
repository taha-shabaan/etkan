"use client";

import { useEffect, useCallback } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

export interface PrototypeVariantMeta {
  key: string;
  name: string;
}

interface PrototypeSwitcherProps {
  variants: PrototypeVariantMeta[];
  current: string;
}

export function PrototypeSwitcher({ variants, current }: PrototypeSwitcherProps) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  const currentIndex = Math.max(
    0,
    variants.findIndex((v) => v.key === current)
  );
  const active = variants[currentIndex] ?? variants[0];

  const selectVariant = useCallback(
    (nextKey: string) => {
      const params = new URLSearchParams(searchParams.toString());
      params.set("variant", nextKey);
      router.replace(`${pathname}?${params.toString()}`, { scroll: false });
    },
    [pathname, router, searchParams]
  );

  const cycle = useCallback(
    (delta: number) => {
      const nextIndex = (currentIndex + delta + variants.length) % variants.length;
      selectVariant(variants[nextIndex].key);
    },
    [currentIndex, selectVariant, variants]
  );

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        cycle(-1);
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        cycle(1);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [cycle]);

  if (process.env.NODE_ENV === "production") {
    return null;
  }

  return (
    <div
      dir="ltr"
      role="region"
      aria-label="UI Prototype Variant Switcher"
      className="fixed bottom-5 left-1/2 z-50 flex -translate-x-1/2 items-center gap-2 rounded-full border border-zinc-700 bg-zinc-950/95 px-2.5 py-1.5 text-sm text-white shadow-2xl backdrop-blur"
    >
      <span className="rounded-full bg-amber-400/20 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-amber-300">
        Prototype
      </span>
      <button
        type="button"
        onClick={() => cycle(-1)}
        aria-label="Previous variant"
        className="flex h-7 w-7 items-center justify-center rounded-full bg-zinc-800 text-zinc-200 transition hover:bg-zinc-700 hover:text-white cursor-pointer"
      >
        ←
      </button>
      <div className="flex items-center gap-2 px-2">
        <span className="font-mono text-xs font-bold text-emerald-400">
          {active.key}
        </span>
        <span className="font-medium text-zinc-100 whitespace-nowrap">
          {active.name}
        </span>
        <span className="text-xs text-zinc-400">
          ({currentIndex + 1}/{variants.length})
        </span>
      </div>
      <button
        type="button"
        onClick={() => cycle(1)}
        aria-label="Next variant"
        className="flex h-7 w-7 items-center justify-center rounded-full bg-zinc-800 text-zinc-200 transition hover:bg-zinc-700 hover:text-white cursor-pointer"
      >
        →
      </button>
    </div>
  );
}
