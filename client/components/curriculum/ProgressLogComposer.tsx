"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  api,
  type ArabicProgressPayload,
  type QuranRecitationPayload,
} from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

export function ProgressLogComposer({
  slug,
  canLog,
}: {
  slug: string | null;
  canLog: boolean;
}) {
  const queryClient = useQueryClient();
  const [subject, setSubject] = useState<"quran" | "arabic">("quran");
  const [studentId, setStudentId] = useState("");
  const [rating, setRating] = useState(5);
  const [notes, setNotes] = useState("");
  const [voiceNoteRef, setVoiceNoteRef] = useState("");
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  // Quran extension fields
  const [trackMode, setTrackMode] = useState<"memorization" | "noorani_qaida" | "noor_al_bayan">("memorization");
  const [sabaqSurah, setSabaqSurah] = useState("67");
  const [sabaqFrom, setSabaqFrom] = useState("1");
  const [sabaqTo, setSabaqTo] = useState("5");
  const [sabaqiSurah, setSabaqiSurah] = useState("66");
  const [sabaqiFrom, setSabaqiFrom] = useState("1");
  const [sabaqiTo, setSabaqiTo] = useState("12");
  const [manzilSurah, setManzilSurah] = useState("1");
  const [manzilFrom, setManzilFrom] = useState("1");
  const [manzilTo, setManzilTo] = useState("7");
  const [readingLesson, setReadingLesson] = useState("");
  const [tajweedNotes, setTajweedNotes] = useState("");

  // Arabic extension fields
  const [levelName, setLevelName] = useState("المستوى الأول");
  const [unitName, setUnitName] = useState("الوحدة الأولى");
  const [lessonName, setLessonName] = useState("");
  const [readingScore, setReadingScore] = useState("90");
  const [listeningScore, setListeningScore] = useState("85");
  const [speakingScore, setSpeakingScore] = useState("80");
  const [writingScore, setWritingScore] = useState("88");
  const [grammarRule, setGrammarRule] = useState("");
  const [vocabWord, setVocabWord] = useState("");
  const [vocabMeaning, setVocabMeaning] = useState("");

  const studentsQuery = useQuery({
    queryKey: queryKeys.students(slug),
    queryFn: () => api.listStudents(slug),
    enabled: canLog,
  });

  const students = studentsQuery.data?.students ?? [];
  const effectiveStudentId = studentId || students[0]?.user_id || "";

  const saveMutation = useMutation({
    mutationFn: () => {
      let extension: QuranRecitationPayload | ArabicProgressPayload;
      if (subject === "quran") {
        if (trackMode === "memorization") {
          extension = {
            track_mode: trackMode,
            new_memorization: {
              surah: Number(sabaqSurah),
              from_ayah: Number(sabaqFrom),
              to_ayah: Number(sabaqTo),
            },
            recent_review:
              sabaqiSurah && sabaqiFrom && sabaqiTo
                ? {
                    surah: Number(sabaqiSurah),
                    from_ayah: Number(sabaqiFrom),
                    to_ayah: Number(sabaqiTo),
                  }
                : undefined,
            old_review:
              manzilSurah && manzilFrom && manzilTo
                ? {
                    surah: Number(manzilSurah),
                    from_ayah: Number(manzilFrom),
                    to_ayah: Number(manzilTo),
                  }
                : undefined,
            tajweed_notes: tajweedNotes.trim() || undefined,
          };
        } else {
          extension = {
            track_mode: trackMode,
            reading_lesson: readingLesson.trim(),
            tajweed_notes: tajweedNotes.trim() || undefined,
          };
        }
      } else {
        extension = {
          level_name: levelName.trim(),
          unit_name: unitName.trim(),
          lesson_name: lessonName.trim(),
          reading_score: readingScore ? Number(readingScore) : undefined,
          listening_score: listeningScore ? Number(listeningScore) : undefined,
          speaking_score: speakingScore ? Number(speakingScore) : undefined,
          writing_score: writingScore ? Number(writingScore) : undefined,
          grammar_rule: grammarRule.trim() || undefined,
          vocab_items:
            vocabWord.trim() && vocabMeaning.trim()
              ? [{ word: vocabWord.trim(), meaning: vocabMeaning.trim(), mastered: true }]
              : [],
        };
      }

      return api.logCurriculumProgress(
        {
          subject_code: subject,
          student_id: effectiveStudentId,
          evaluation_rating: rating,
          notes: notes.trim() || undefined,
          voice_note_ref: voiceNoteRef.trim() || undefined,
          extension,
        },
        slug
      );
    },
    onSuccess: () => {
      setNotice({
        kind: "ok",
        text:
          subject === "quran"
            ? "تم حفظ سجل التسميع بنجاح وظهر فوراً لدى الطالب وولي الأمر."
            : "تم حفظ سجل تقدم اللغة العربية بنجاح.",
      });
      setNotes("");
      setTajweedNotes("");
      setLessonName("");
      setVocabWord("");
      setVocabMeaning("");
      queryClient.invalidateQueries({ queryKey: queryKeys.progressLogsPrefix });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر حفظ سجل التقدم.",
      });
    },
  });

  if (!canLog) {
    return null;
  }

  return (
    <div
      data-testid="curriculum-progress-composer"
      className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold text-neutral-900">
            تسجيل تقدم الطالب (Core LMS + إضافات المواد)
          </h3>
          <p className="text-xs text-neutral-500">
            يدعم سجل التسميع الثلاثي للقرآن ومسارات القاعدة النورانية ونور البيان، وسجل اللغة العربية بأربع مهارات
          </p>
        </div>

        <div className="flex items-center gap-1 rounded-lg border border-neutral-200 bg-[#FAFAFA] p-1 text-xs">
          <button
            type="button"
            data-testid="curriculum-tab-quran"
            onClick={() => setSubject("quran")}
            className={`rounded-md px-3 py-1 font-medium cursor-pointer ${
              subject === "quran" ? "bg-emerald-600 text-white" : "text-neutral-600"
            }`}
          >
            القرآن الكريم
          </button>
          <button
            type="button"
            data-testid="curriculum-tab-arabic"
            onClick={() => setSubject("arabic")}
            className={`rounded-md px-3 py-1 font-medium cursor-pointer ${
              subject === "arabic" ? "bg-sky-600 text-white" : "text-neutral-600"
            }`}
          >
            اللغة العربية
          </button>
        </div>
      </div>

      {notice && (
        <div
          data-testid={notice.kind === "err" ? "curriculum-error" : "curriculum-notice"}
          className={`rounded-lg border px-3.5 py-2 text-xs ${
            notice.kind === "err"
              ? "border-rose-200 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
          }`}
        >
          {notice.text}
        </div>
      )}

      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (!effectiveStudentId) return;
          saveMutation.mutate();
        }}
        className="space-y-4 text-xs"
      >
        <div className="grid gap-3 md:grid-cols-3">
          <label className="space-y-1">
            <span className="font-medium text-neutral-700">الطالب</span>
            <select
              data-testid="curriculum-student-select"
              value={effectiveStudentId}
              onChange={(e) => setStudentId(e.target.value)}
              className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 outline-none focus:border-emerald-400"
              required
            >
              {students.length === 0 ? (
                <option value="">لا يوجد طلاب</option>
              ) : (
                students.map((st) => (
                  <option key={st.user_id} value={st.user_id}>
                    {st.first_name} {st.last_name}
                  </option>
                ))
              )}
            </select>
          </label>

          <label className="space-y-1">
            <span className="font-medium text-neutral-700">التقييم (١–٥)</span>
            <select
              data-testid="curriculum-rating-select"
              value={rating}
              onChange={(e) => setRating(Number(e.target.value))}
              className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 outline-none focus:border-emerald-400"
            >
              {[5, 4, 3, 2, 1].map((n) => (
                <option key={n} value={n}>
                  {n} / 5
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="font-medium text-neutral-700">مرجع تسجيل صوتي (اختياري)</span>
            <input
              data-testid="curriculum-voice-ref"
              value={voiceNoteRef}
              onChange={(e) => setVoiceNoteRef(e.target.value)}
              placeholder="https://..."
              className="w-full rounded-lg border border-neutral-200 px-3 py-2 outline-none focus:border-emerald-400"
            />
          </label>
        </div>

        {subject === "quran" ? (
          <div className="space-y-3 rounded-lg border border-emerald-100 bg-emerald-50/30 p-3.5">
            <label className="inline-flex items-center gap-2 font-medium text-emerald-950">
              <span>المسار:</span>
              <select
                value={trackMode}
                onChange={(e) =>
                  setTrackMode(
                    e.target.value as "memorization" | "noorani_qaida" | "noor_al_bayan"
                  )
                }
                className="rounded-md border border-emerald-200 bg-white px-2 py-1 text-xs"
              >
                <option value="memorization">الحفظ الثلاثي (جديد / قريب / بعيد)</option>
                <option value="noorani_qaida">القاعدة النورانية</option>
                <option value="noor_al_bayan">نور البيان</option>
              </select>
            </label>

            {trackMode === "memorization" ? (
              <div className="grid gap-3 md:grid-cols-3">
                <div className="space-y-1">
                  <p className="font-medium text-neutral-800">الحفظ الجديد (سورة / من / إلى)</p>
                  <div className="grid grid-cols-3 gap-1.5">
                    <input data-testid="quran-sabaq-surah" type="number" min={1} max={114} value={sabaqSurah} onChange={(e) => setSabaqSurah(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="سورة" />
                    <input data-testid="quran-sabaq-from" type="number" min={1} value={sabaqFrom} onChange={(e) => setSabaqFrom(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="من" />
                    <input data-testid="quran-sabaq-to" type="number" min={1} value={sabaqTo} onChange={(e) => setSabaqTo(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="إلى" />
                  </div>
                </div>
                <div className="space-y-1">
                  <p className="font-medium text-neutral-800">مراجعة قريبة (سورة / من / إلى)</p>
                  <div className="grid grid-cols-3 gap-1.5">
                    <input type="number" min={1} max={114} value={sabaqiSurah} onChange={(e) => setSabaqiSurah(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="سورة" />
                    <input type="number" min={1} value={sabaqiFrom} onChange={(e) => setSabaqiFrom(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="من" />
                    <input type="number" min={1} value={sabaqiTo} onChange={(e) => setSabaqiTo(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="إلى" />
                  </div>
                </div>
                <div className="space-y-1">
                  <p className="font-medium text-neutral-800">مراجعة بعيدة (سورة / من / إلى)</p>
                  <div className="grid grid-cols-3 gap-1.5">
                    <input type="number" min={1} max={114} value={manzilSurah} onChange={(e) => setManzilSurah(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="سورة" />
                    <input type="number" min={1} value={manzilFrom} onChange={(e) => setManzilFrom(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="من" />
                    <input type="number" min={1} value={manzilTo} onChange={(e) => setManzilTo(e.target.value)} className="rounded border border-neutral-200 bg-white px-2 py-1.5" placeholder="إلى" />
                  </div>
                </div>
              </div>
            ) : (
              <input
                value={readingLesson}
                onChange={(e) => setReadingLesson(e.target.value)}
                placeholder="اسم الدرس (مثال: الدرس الثالث - الحروف المتحركة)"
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2"
                required
              />
            )}

            <input
              data-testid="quran-tajweed-notes"
              value={tajweedNotes}
              onChange={(e) => setTajweedNotes(e.target.value)}
              placeholder="ملاحظات التجويد والمخارج..."
              className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2"
            />
          </div>
        ) : (
          <div className="space-y-3 rounded-lg border border-sky-100 bg-sky-50/30 p-3.5">
            <div className="grid gap-3 md:grid-cols-3">
              <input value={levelName} onChange={(e) => setLevelName(e.target.value)} placeholder="المستوى" className="rounded-lg border border-neutral-200 bg-white px-3 py-2" required />
              <input value={unitName} onChange={(e) => setUnitName(e.target.value)} placeholder="الوحدة" className="rounded-lg border border-neutral-200 bg-white px-3 py-2" required />
              <input data-testid="arabic-lesson-name" value={lessonName} onChange={(e) => setLessonName(e.target.value)} placeholder="الدرس" className="rounded-lg border border-neutral-200 bg-white px-3 py-2" required />
            </div>
            <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
              <label className="space-y-1"><span>القراءة</span><input type="number" min={0} max={100} value={readingScore} onChange={(e) => setReadingScore(e.target.value)} className="w-full rounded border border-neutral-200 bg-white px-2 py-1.5" /></label>
              <label className="space-y-1"><span>الاستماع</span><input type="number" min={0} max={100} value={listeningScore} onChange={(e) => setListeningScore(e.target.value)} className="w-full rounded border border-neutral-200 bg-white px-2 py-1.5" /></label>
              <label className="space-y-1"><span>التحدث</span><input type="number" min={0} max={100} value={speakingScore} onChange={(e) => setSpeakingScore(e.target.value)} className="w-full rounded border border-neutral-200 bg-white px-2 py-1.5" /></label>
              <label className="space-y-1"><span>الكتابة</span><input type="number" min={0} max={100} value={writingScore} onChange={(e) => setWritingScore(e.target.value)} className="w-full rounded border border-neutral-200 bg-white px-2 py-1.5" /></label>
            </div>
            <div className="grid gap-2 md:grid-cols-3">
              <input value={grammarRule} onChange={(e) => setGrammarRule(e.target.value)} placeholder="القاعدة النحوية (اختياري)" className="rounded-lg border border-neutral-200 bg-white px-3 py-2" />
              <input value={vocabWord} onChange={(e) => setVocabWord(e.target.value)} placeholder="مفردة جديدة" className="rounded-lg border border-neutral-200 bg-white px-3 py-2" />
              <input value={vocabMeaning} onChange={(e) => setVocabMeaning(e.target.value)} placeholder="المعنى" className="rounded-lg border border-neutral-200 bg-white px-3 py-2" />
            </div>
          </div>
        )}

        <div className="flex flex-wrap items-center gap-2">
          <input
            data-testid="curriculum-notes"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="ملاحظة عامة للطالب وولي الأمر..."
            className="flex-1 rounded-lg border border-neutral-200 bg-[#FAFAFA] px-3 py-2 outline-none focus:border-emerald-400"
          />
          <button
            type="submit"
            data-testid="curriculum-save-btn"
            disabled={saveMutation.isPending || !effectiveStudentId}
            className="rounded-lg bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
          >
            {saveMutation.isPending ? "جارٍ الحفظ..." : "حفظ سجل التقدم"}
          </button>
        </div>
      </form>
    </div>
  );
}
