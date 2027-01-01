"use client";

import { useQuery } from "@tanstack/react-query";
import {
  api,
  type ArabicProgressPayload,
  type QuranRecitationPayload,
} from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

function formatRange(r?: { surah: number; from_ayah: number; to_ayah: number }) {
  if (!r) return "—";
  return `سورة ${r.surah} (${r.from_ayah}–${r.to_ayah})`;
}

function isSafeRef(raw?: string): raw is string {
  if (!raw) return false;
  const trimmed = raw.trim();
  return /^(https?:\/\/|\/(?!\/))/i.test(trimmed);
}

export function StudentProgressFeed({
  slug,
  studentId,
}: {
  slug: string | null;
  studentId?: string;
}) {
  const logsQuery = useQuery({
    queryKey: queryKeys.progressLogs(slug, studentId),
    queryFn: () =>
      api.listCurriculumProgress({ student_id: studentId, limit: 20 }, slug),
  });

  const logs = logsQuery.data?.progress_logs ?? [];

  return (
    <div className="space-y-4" data-testid="student-progress-feed">
      {logsQuery.isLoading ? (
        <div className="rounded-xl border border-neutral-200/80 bg-white p-5 text-xs text-neutral-500">
          جارٍ تحميل سجل التقدم...
        </div>
      ) : logs.length === 0 ? (
        <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-6 text-center text-xs text-neutral-500">
          لا توجد سجلات تقدم مسجلة بعد.
        </div>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {logs.map((log) => {
            if (log.subject_code === "quran") {
              const q = (log.extension ?? {}) as QuranRecitationPayload;
              return (
                <div
                  key={log.id}
                  data-testid={`progress-log-${log.id}`}
                  className="rounded-xl border border-emerald-200/70 bg-white p-5 space-y-2 text-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold text-emerald-900">
                      سجل القرآن الكريم
                    </span>
                    {log.evaluation_rating && (
                      <span className="rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700">
                        تقييم {log.evaluation_rating}/5
                      </span>
                    )}
                  </div>
                  {q.track_mode === "memorization" ? (
                    <>
                      <p>
                        <strong className="text-neutral-900">الحفظ الجديد:</strong>{" "}
                        {formatRange(q.new_memorization)}
                      </p>
                      <p>
                        <strong className="text-neutral-900">المراجعة القريبة:</strong>{" "}
                        {formatRange(q.recent_review)}
                      </p>
                      <p>
                        <strong className="text-neutral-900">المراجعة البعيدة:</strong>{" "}
                        {formatRange(q.old_review)}
                      </p>
                    </>
                  ) : (
                    <p>
                      <strong className="text-neutral-900">الدرس القرائي:</strong>{" "}
                      {q.reading_lesson || "—"}
                    </p>
                  )}
                  {q.tajweed_notes && (
                    <p className="rounded-lg bg-emerald-50/50 p-2.5 text-emerald-950">
                      تجويد: {q.tajweed_notes}
                    </p>
                  )}
                  {log.notes && <p className="text-neutral-600">{log.notes}</p>}
                  {isSafeRef(log.voice_note_ref) && (
                    <a
                      href={log.voice_note_ref}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-block text-emerald-700 underline"
                    >
                      استماع للملاحظة الصوتية
                    </a>
                  )}
                </div>
              );
            }

            if (log.subject_code === "arabic") {
              const a = (log.extension ?? {}) as ArabicProgressPayload;
              return (
                <div
                  key={log.id}
                  data-testid={`progress-log-${log.id}`}
                  className="rounded-xl border border-sky-200/70 bg-white p-5 space-y-2 text-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold text-sky-900">
                      سجل اللغة العربية
                    </span>
                    {log.evaluation_rating && (
                      <span className="rounded-full bg-sky-50 px-2.5 py-0.5 text-[11px] font-medium text-sky-700">
                        تقييم {log.evaluation_rating}/5
                      </span>
                    )}
                  </div>
                  <p className="text-neutral-700">
                    {a.level_name} · {a.unit_name} · {a.lesson_name}
                  </p>
                  <div className="grid grid-cols-2 gap-1.5 text-[11px] text-neutral-600">
                    <span>القراءة: {a.reading_score ?? "—"}</span>
                    <span>الاستماع: {a.listening_score ?? "—"}</span>
                    <span>التحدث: {a.speaking_score ?? "—"}</span>
                    <span>الكتابة: {a.writing_score ?? "—"}</span>
                  </div>
                  {a.grammar_rule && (
                    <p className="rounded-lg bg-sky-50/50 p-2.5 text-sky-950">
                      القاعدة: {a.grammar_rule}
                    </p>
                  )}
                  {a.vocab_items && a.vocab_items.length > 0 && (
                    <div className="flex flex-wrap gap-1.5">
                      {a.vocab_items.map((item, idx) => (
                        <span
                          key={`${item.word}-${idx}`}
                          className="rounded-full border border-sky-200/70 bg-sky-50/60 px-2.5 py-0.5 text-[11px] text-sky-900"
                        >
                          {item.word} — {item.meaning}
                        </span>
                      ))}
                    </div>
                  )}
                  {log.notes && <p className="text-neutral-600">{log.notes}</p>}
                  {isSafeRef(log.voice_note_ref) && (
                    <a
                      href={log.voice_note_ref}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-block text-sky-700 underline"
                    >
                      استماع للملاحظة الصوتية
                    </a>
                  )}
                </div>
              );
            }

            return (
              <div
                key={log.id}
                data-testid={`progress-log-${log.id}`}
                className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-2 text-xs"
              >
                <p className="text-sm font-semibold text-neutral-900">
                  {log.subject_code}
                </p>
                {log.notes && <p className="text-neutral-600">{log.notes}</p>}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
