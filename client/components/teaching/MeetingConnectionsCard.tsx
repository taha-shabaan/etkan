"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  api,
  type MeetingConnectionView,
  type MeetingProviderKey,
} from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

const PROVIDER_LABELS: Record<MeetingProviderKey, string> = {
  zoom: "Zoom",
  google_meet: "Google Meet",
};

function isSafeRedirectURL(raw: string): boolean {
  return /^https?:\/\//i.test(raw.trim());
}

export function MeetingConnectionsCard({ slug }: { slug: string | null }) {
  const queryClient = useQueryClient();
  const [errorText, setErrorText] = useState<string | null>(null);

  const connsQuery = useQuery({
    queryKey: queryKeys.meetingConnections(slug),
    queryFn: () => api.listMeetingConnections(slug),
    retry: false,
  });

  const connectMutation = useMutation({
    mutationFn: (provider: MeetingProviderKey) =>
      api.connectMeetingProvider(provider, slug),
    onSuccess: (res) => {
      setErrorText(null);
      if (isSafeRedirectURL(res.auth_url)) {
        window.location.assign(res.auth_url);
      } else {
        setErrorText("رابط المصادقة غير صالح.");
      }
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 503) {
        setErrorText("المزوّد غير مفعّل بعد على الخادم — يمكنك استخدام رابط يدوي.");
      } else {
        setErrorText(err instanceof ApiError ? err.message : "تعذّر بدء الربط.");
      }
    },
  });

  const disconnectMutation = useMutation({
    mutationFn: (provider: MeetingProviderKey) =>
      api.disconnectMeetingProvider(provider, slug),
    onSuccess: () => {
      setErrorText(null);
      queryClient.invalidateQueries({ queryKey: queryKeys.meetingConnections(slug) });
    },
    onError: (err) => {
      setErrorText(err instanceof ApiError ? err.message : "تعذّر فصل الحساب.");
    },
  });

  if (connsQuery.isLoading) {
    return (
      <div
        data-testid="meeting-connections-card"
        className="mt-5 rounded-xl border border-neutral-200/80 bg-[#FAFAFA] p-3 text-[11px] text-neutral-500"
      >
        <p className="font-semibold text-neutral-700">ربط حسابات البث (OAuth)</p>
        <p className="mt-1.5 text-[10px]">جارٍ التحقق من حالة الربط...</p>
      </div>
    );
  }

  if (connsQuery.isError) {
    return (
      <div
        data-testid="meeting-connections-card"
        className="mt-5 rounded-xl border border-rose-200/80 bg-rose-50/70 p-3 text-[11px] text-rose-800"
      >
        <p className="font-semibold">ربط حسابات البث (OAuth)</p>
        <p className="mt-1 text-[10px]">تعذّر تحميل حالة الاتصال حالياً.</p>
      </div>
    );
  }

  const connections: MeetingConnectionView[] = connsQuery.data?.connections ?? [
    { provider: "zoom", configured: false, connected: false },
    { provider: "google_meet", configured: false, connected: false },
  ];

  const busy = connectMutation.isPending || disconnectMutation.isPending;

  return (
    <div
      data-testid="meeting-connections-card"
      className="mt-5 rounded-xl border border-neutral-200/80 bg-[#FAFAFA] p-3 text-[11px]"
    >
      <p className="font-semibold text-neutral-700">ربط حسابات البث (OAuth)</p>
      <div className="mt-2 space-y-1.5">
        {connections.map((conn) => (
          <div
            key={conn.provider}
            data-testid={`meeting-conn-${conn.provider}`}
            className="rounded-md border border-neutral-200/70 bg-white px-2 py-1.5"
          >
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium text-neutral-800">
                {PROVIDER_LABELS[conn.provider]}
              </span>
              {conn.connected ? (
                <button
                  type="button"
                  data-testid={`meeting-disconnect-${conn.provider}`}
                  disabled={busy}
                  onClick={() => disconnectMutation.mutate(conn.provider)}
                  className="text-emerald-700 font-medium hover:text-rose-700 disabled:opacity-50 cursor-pointer"
                  title="اضغط لفصل الحساب"
                >
                  متصل ✓
                </button>
              ) : conn.configured ? (
                <button
                  type="button"
                  data-testid={`meeting-connect-${conn.provider}`}
                  disabled={busy}
                  onClick={() => connectMutation.mutate(conn.provider)}
                  className="text-neutral-500 hover:text-emerald-700 disabled:opacity-50 cursor-pointer"
                >
                  ربط
                </button>
              ) : (
                <span className="text-[10px] text-neutral-400">رابط يدوي</span>
              )}
            </div>
            {conn.connected && conn.account_email && (
              <p className="mt-0.5 truncate text-[10px] text-neutral-400" dir="ltr">
                {conn.account_email}
              </p>
            )}
          </div>
        ))}
      </div>
      {errorText && (
        <p data-testid="meeting-conn-error" className="mt-2 text-[10px] text-rose-700">
          {errorText}
        </p>
      )}
    </div>
  );
}
