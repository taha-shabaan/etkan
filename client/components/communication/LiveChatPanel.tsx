"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  api,
  type ChatMessageView,
  type ConversationKind,
  type ConversationView,
} from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

const KIND_LABELS: Record<ConversationKind, { label: string; className: string }> = {
  direct: {
    label: "محادثة مباشرة",
    className: "bg-emerald-50 text-emerald-700 border-emerald-200/70",
  },
  class_group: {
    label: "محادثة الحلقة",
    className: "bg-sky-50 text-sky-700 border-sky-200/70",
  },
  announcement: {
    label: "إعلان",
    className: "bg-amber-50 text-amber-800 border-amber-200/70",
  },
};

function isSafeAttachmentUrl(raw: string | undefined): raw is string {
  if (!raw) return false;
  return /^(https?:\/\/|\/)/i.test(raw.trim());
}

export function LiveChatPanel({
  slug,
  currentUserId,
  canModerateAll,
  canPostAnnouncements,
}: {
  slug: string | null;
  currentUserId: string;
  canModerateAll: boolean;
  canPostAnnouncements: boolean;
}) {
  const queryClient = useQueryClient();
  const [scope, setScope] = useState<"own" | "all">("own");
  const [selectedId, setSelectedId] = useState<string>("");
  const [draft, setDraft] = useState("");
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [showAnnouncementForm, setShowAnnouncementForm] = useState(false);
  const [announcementTitle, setAnnouncementTitle] = useState("");
  const [wsConnected, setWsConnected] = useState(false);

  const effectiveScope: "own" | "all" = canModerateAll ? scope : "own";

  const convsQuery = useQuery({
    queryKey: queryKeys.conversations(slug, effectiveScope),
    queryFn: () =>
      api.listConversations(slug, effectiveScope === "all" ? "all" : undefined),
    refetchInterval: wsConnected ? false : 4000,
  });

  const conversations: ConversationView[] = convsQuery.data?.conversations ?? [];
  const activeConv =
    conversations.find((c) => c.id === selectedId) ?? conversations[0] ?? null;
  const activeConvId = activeConv?.id ?? "";

  const messagesQuery = useQuery({
    queryKey: queryKeys.chatMessages(slug, activeConvId),
    queryFn: () => api.listMessages(activeConvId, slug),
    enabled: Boolean(activeConvId),
    refetchInterval: wsConnected ? false : 4000,
  });

  const messages: ChatMessageView[] = messagesQuery.data?.messages ?? [];

  // Subscribe to real-time WebSocket updates (same-origin WS locally/custom domain,
  // or short-lived WS ticket against NEXT_PUBLIC_WS_URL across Vercel -> Render).
  useEffect(() => {
    if (typeof window === "undefined" || !slug) return;
    let cancelled = false;
    let socket: WebSocket | null = null;

    const handleFrame = (event: MessageEvent) => {
      try {
        const parsed = JSON.parse(String(event.data)) as {
          type?: string;
          conversation_id?: string;
        };
        if (parsed.type === "chat.message.created" && parsed.conversation_id) {
          queryClient.invalidateQueries({
            queryKey: queryKeys.chatMessages(slug, parsed.conversation_id),
          });
          queryClient.invalidateQueries({
            queryKey: queryKeys.conversations(slug, effectiveScope),
          });
        }
      } catch {
        // Ignore non-JSON frames.
      }
    };

    const connect = async () => {
      let wsUrl: string;
      const remoteOrigin = process.env.NEXT_PUBLIC_WS_URL?.trim();
      if (remoteOrigin) {
        try {
          const { ticket } = await api.getChatWSTicket(slug);
          if (cancelled) return;
          const wsOrigin = remoteOrigin
            .replace(/^https:\/\//i, "wss://")
            .replace(/^http:\/\//i, "ws://")
            .replace(/\/+$/, "");
          wsUrl = `${wsOrigin}/api/v1/academy/communication/ws?academy=${encodeURIComponent(slug)}&ticket=${encodeURIComponent(ticket)}`;
        } catch {
          return;
        }
      } else {
        const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
        wsUrl = `${protocol}//${window.location.host}/api/v1/academy/communication/ws`;
      }

      if (cancelled) return;
      try {
        socket = new WebSocket(wsUrl);
        socket.onopen = () => setWsConnected(true);
        socket.onclose = () => setWsConnected(false);
        socket.onerror = () => setWsConnected(false);
        socket.onmessage = handleFrame;
      } catch {
        // Graceful fallback to 4s query polling remains active.
      }
    };

    void connect();
    return () => {
      cancelled = true;
      socket?.close();
    };
  }, [slug, effectiveScope, queryClient]);

  const sendMutation = useMutation({
    mutationFn: () => api.sendTextMessage(activeConvId, draft, slug),
    onSuccess: (created) => {
      setDraft("");
      setNotice(null);
      queryClient.setQueryData<{ messages: ChatMessageView[] }>(
        queryKeys.chatMessages(slug, created.conversation_id),
        (prev) => ({ messages: [...(prev?.messages ?? []), created] })
      );
      queryClient.invalidateQueries({
        queryKey: queryKeys.conversations(slug, effectiveScope),
      });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إرسال الرسالة.",
      });
    },
  });

  const announcementMutation = useMutation({
    mutationFn: () => api.createAnnouncement(announcementTitle, slug),
    onSuccess: (created) => {
      setAnnouncementTitle("");
      setShowAnnouncementForm(false);
      setSelectedId(created.id);
      setNotice({ kind: "ok", text: "تم إنشاء قناة الإعلان بنجاح." });
      queryClient.invalidateQueries({
        queryKey: queryKeys.conversations(slug, effectiveScope),
      });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إنشاء الإعلان.",
      });
    },
  });

  const uploadMutation = useMutation({
    mutationFn: ({
      file,
      messageType,
    }: {
      file: File;
      messageType: "voice_note" | "image" | "file";
    }) =>
      api.uploadChatAttachment(
        activeConvId,
        { file, messageType, body: draft.trim() || undefined },
        slug
      ),
    onSuccess: (created) => {
      setDraft("");
      setNotice({ kind: "ok", text: "تم رفع المرفق وإرساله بنجاح." });
      queryClient.setQueryData<{ messages: ChatMessageView[] }>(
        queryKeys.chatMessages(slug, created.conversation_id),
        (prev) => ({ messages: [...(prev?.messages ?? []), created] })
      );
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر رفع المرفق.",
      });
    },
  });

  return (
    <div className="space-y-4" data-testid="live-chat-panel">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            المحادثات الآمنة والتسجيلات الصوتية
          </h2>
          <p className="mt-0.5 text-xs text-neutral-500">
            رسائل فورية آمنة للأطفال — يُمنع التواصل المباشر بين الطلبة ويظهر سجل الطفل تلقائياً لولي الأمر
          </p>
        </div>

        <div className="flex items-center gap-2">
          {canModerateAll && (
            <button
              type="button"
              data-testid="chat-moderate-toggle"
              onClick={() => setScope((s) => (s === "all" ? "own" : "all"))}
              className={`rounded-lg border px-3 py-1.5 text-xs font-medium transition cursor-pointer ${
                effectiveScope === "all"
                  ? "border-emerald-600 bg-emerald-600 text-white"
                  : "border-neutral-200 bg-white text-neutral-700 hover:bg-neutral-50"
              }`}
            >
              {effectiveScope === "all" ? "وضع الإشراف: كل المحادثات" : "مراجعة محادثات الأكاديمية"}
            </button>
          )}
          {canPostAnnouncements && (
            <button
              type="button"
              data-testid="chat-new-announcement"
              onClick={() => setShowAnnouncementForm((v) => !v)}
              className="rounded-lg bg-neutral-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-neutral-800 cursor-pointer"
            >
              إعلان جديد
            </button>
          )}
        </div>
      </div>

      {notice && (
        <div
          data-testid={notice.kind === "err" ? "chat-error" : "chat-notice"}
          className={`rounded-lg border px-4 py-2 text-xs ${
            notice.kind === "err"
              ? "border-rose-200 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
          }`}
        >
          {notice.text}
        </div>
      )}

      {showAnnouncementForm && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            announcementMutation.mutate();
          }}
          className="flex flex-wrap items-center gap-2 rounded-xl border border-neutral-200/80 bg-white p-3"
        >
          <input
            value={announcementTitle}
            onChange={(e) => setAnnouncementTitle(e.target.value)}
            placeholder="عنوان الإعلان (مثال: جدول شهر رمضان)"
            className="flex-1 rounded-lg border border-neutral-200 px-3 py-1.5 text-xs text-neutral-900 outline-none focus:border-emerald-400"
            required
          />
          <button
            type="submit"
            disabled={announcementMutation.isPending}
            className="rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 cursor-pointer"
          >
            إنشاء
          </button>
        </form>
      )}

      <div className="grid gap-4 lg:grid-cols-12">
        {/* Conversation List */}
        <div className="space-y-2 lg:col-span-4">
          {convsQuery.isLoading ? (
            <div className="rounded-xl border border-neutral-200/80 bg-white p-4 text-xs text-neutral-500">
              جارٍ تحميل المحادثات...
            </div>
          ) : conversations.length === 0 ? (
            <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-6 text-center text-xs text-neutral-500">
              لا توجد محادثات حالياً.
            </div>
          ) : (
            conversations.map((conv) => {
              const meta = KIND_LABELS[conv.kind];
              const selected = conv.id === activeConvId;
              return (
                <button
                  key={conv.id}
                  type="button"
                  data-testid={`chat-conv-${conv.id}`}
                  onClick={() => setSelectedId(conv.id)}
                  className={`w-full rounded-xl border p-3.5 text-start transition cursor-pointer ${
                    selected
                      ? "border-neutral-900 bg-white shadow-xs"
                      : "border-neutral-200/80 bg-white/70 hover:border-neutral-300"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-xs font-semibold text-neutral-900">
                      {conv.title || meta.label}
                    </span>
                    <span
                      className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${meta.className}`}
                    >
                      {meta.label}
                    </span>
                  </div>
                  {conv.read_only && (
                    <p className="mt-1 text-[10px] text-amber-700">للقراءة والمراقبة فقط</p>
                  )}
                </button>
              );
            })
          )}
        </div>

        {/* Active Conversation Thread */}
        <div className="flex min-h-[420px] flex-col justify-between rounded-2xl border border-neutral-200/80 bg-white p-4 lg:col-span-8">
          {!activeConv ? (
            <div className="flex flex-1 items-center justify-center text-xs text-neutral-400">
              اختر محادثة لعرض الرسائل
            </div>
          ) : (
            <>
              <div className="space-y-3 overflow-y-auto pb-4" data-testid="chat-message-list">
                {activeConv.read_only && (
                  <div
                    data-testid="chat-readonly-banner"
                    className="rounded-lg border border-amber-200 bg-amber-50/80 px-3 py-2 text-[11px] text-amber-900"
                  >
                    {activeConv.kind === "announcement"
                      ? "قناة إعلانات أحادية الاتجاه — للقراءة فقط."
                      : effectiveScope === "all"
                        ? "وضع الإشراف على الأكاديمية — مراجعة للقراءة فقط."
                        : "وضع المراقبة التلقائية لولي الأمر — يمكنك قراءة محادثات طفلك دون الكتابة فيها."}
                  </div>
                )}

                {messagesQuery.isLoading ? (
                  <p className="text-xs text-neutral-400">جارٍ تحميل الرسائل...</p>
                ) : messages.length === 0 ? (
                  <p className="text-xs text-neutral-400">لا توجد رسائل بعد.</p>
                ) : (
                  messages.map((m) => {
                    const mine = m.sender_id === currentUserId;
                    return (
                      <div
                        key={m.id}
                        data-testid={`chat-msg-${m.id}`}
                        className={`flex flex-col ${mine ? "items-start" : "items-end"}`}
                      >
                        <div
                          className={`max-w-[80%] rounded-xl px-3.5 py-2.5 text-xs ${
                            mine
                              ? "bg-emerald-600 text-white"
                              : "border border-neutral-200/80 bg-[#FAFAFA] text-neutral-900"
                          }`}
                        >
                          {m.body && <p className="whitespace-pre-wrap">{m.body}</p>}
                          {m.message_type === "voice_note" && (
                            <div className="mt-1.5 flex items-center gap-2 text-[11px]">
                              <span className="rounded bg-black/10 px-1.5 py-0.5">
                                تسجيل صوتي ({m.duration_seconds ?? 0} ث)
                              </span>
                              {isSafeAttachmentUrl(m.attachment_url) && (
                                <a
                                  href={m.attachment_url}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="underline"
                                >
                                  استماع
                                </a>
                              )}
                            </div>
                          )}
                          {(m.message_type === "image" || m.message_type === "file") &&
                            isSafeAttachmentUrl(m.attachment_url) && (
                              <a
                                href={m.attachment_url}
                                target="_blank"
                                rel="noreferrer"
                                className="mt-1.5 block text-[11px] underline"
                              >
                                عرض المرفق
                              </a>
                            )}
                        </div>
                      </div>
                    );
                  })
                )}
              </div>

              {!activeConv.read_only && (
                <form
                  data-testid="chat-composer-form"
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (!draft.trim()) return;
                    sendMutation.mutate();
                  }}
                  className="flex flex-wrap items-center gap-2 border-t border-neutral-100 pt-3"
                >
                  <input
                    data-testid="chat-composer-input"
                    value={draft}
                    onChange={(e) => setDraft(e.target.value)}
                    placeholder="اكتب رسالتك أو ملاحظة التسميع..."
                    className="flex-1 rounded-lg border border-neutral-200 bg-[#FAFAFA] px-3 py-2 text-xs text-neutral-900 outline-none focus:border-emerald-400"
                  />
                  <label className="rounded-lg border border-neutral-200 bg-white px-2.5 py-2 text-xs text-neutral-600 hover:bg-neutral-50 cursor-pointer">
                    صوت/مرفق
                    <input
                      type="file"
                      className="hidden"
                      accept="audio/*,image/*,.pdf,.txt,.doc,.docx"
                      onChange={(e) => {
                        const file = e.target.files?.[0];
                        if (!file) return;
                        const messageType = file.type.startsWith("audio/")
                          ? "voice_note"
                          : file.type.startsWith("image/")
                            ? "image"
                            : "file";
                        uploadMutation.mutate({ file, messageType });
                        e.target.value = "";
                      }}
                    />
                  </label>
                  <button
                    type="submit"
                    data-testid="chat-send-btn"
                    disabled={sendMutation.isPending || !draft.trim()}
                    className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
                  >
                    إرسال
                  </button>
                </form>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}
