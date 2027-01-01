// THROWAWAY UI PROTOTYPE
// Plan: Three radically different variants of the Etkan Academy & Teacher Dashboard,
// switchable via ?variant= (A, B, C) and a floating bottom bar, on the existing /dashboard route.

import { Suspense } from "react";
import { DashboardPrototypeShell } from "./_prototype/DashboardPrototypeShell";

export default function DashboardPage() {
  return (
    <Suspense fallback={<div className="p-8 text-sm text-zinc-500">Loading dashboard prototype...</div>}>
      <DashboardPrototypeShell />
    </Suspense>
  );
}
