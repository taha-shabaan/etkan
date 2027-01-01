export default function Loading() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-[#FAFAFA] px-6">
      <div className="w-full max-w-xl space-y-3" aria-busy="true">
        <div className="h-10 animate-pulse rounded-xl bg-neutral-200/60" />
        <div className="h-32 animate-pulse rounded-xl bg-neutral-200/60" />
        <div className="h-24 animate-pulse rounded-xl bg-neutral-200/60" />
      </div>
    </div>
  );
}
