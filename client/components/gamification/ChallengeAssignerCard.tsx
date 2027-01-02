"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api, type MiniGameTemplate } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

export function ChallengeAssignerCard({
  slug,
  canAssign,
}: {
  slug: string | null;
  canAssign: boolean;
}) {
  const queryClient = useQueryClient();
  const [title, setTitle] = useState("ترتيب آيات سورة الملك");
  const [subject, setSubject] = useState<"quran" | "arabic">("quran");
  const [template, setTemplate] = useState<MiniGameTemplate>("sequence");
  const [studentId, setStudentId] = useState("");
  const [xpReward, setXpReward] = useState("60");
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const studentsQuery = useQuery({
    queryKey: queryKeys.students(slug),
    queryFn: () => api.listStudents(slug),
    enabled: canAssign,
  });
  const students = studentsQuery.data?.students ?? [];
  const effectiveStudentId = studentId || students[0]?.user_id || "";

  const createMutation = useMutation({
    mutationFn: () => {
      const contentPayload =
        template === "sequence"
          ? { items: ["تبارك الذي بيده الملك", "وهو على كل شيء قدير", "الذي خلق الموت والحياة"] }
          : template === "match"
            ? {
                pairs: [
                  { id: "p1", left: "قلقلة", right: "قُلْ هُوَ اللَّهُ أَحَدٌ" },
                  { id: "p2", left: "إظهار حلقي", right: "مِنْ خَوْفٍ" },
                ],
              }
            : {
                questions: [
                  {
                    prompt: "ما الجمع الصحيح لكلمة كتاب؟",
                    options: ["كُتُب", "كَاتِبُون"],
                    answer_index: 0,
                  },
                ],
              };
      return api.createGamificationChallenge(
        {
          subject_code: subject,
          template,
          title: title.trim(),
          content_payload: contentPayload,
          xp_reward: Number(xpReward) || 50,
          is_practice: !effectiveStudentId,
          assigned_student_id: effectiveStudentId || undefined,
        },
        slug
      );
    },
    onSuccess: (created) => {
      setNotice({
        kind: "ok",
        text: `تم إرسال التحدي «${created.title}» (${created.xp_reward} XP) بنجاح.`,
      });
      queryClient.invalidateQueries({ queryKey: queryKeys.gamificationChallenges(slug) });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إرسال التحدي.",
      });
    },
  });

  if (!canAssign) {
    return null;
  }

  return (
    <form
      data-testid="challenge-assigner-card"
      onSubmit={(e) => {
        e.preventDefault();
        if (!title.trim()) return;
        createMutation.mutate();
      }}
      className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-4 text-xs"
    >
      <div>
        <h3 className="text-sm font-semibold text-neutral-900">
          إنشاء وإسناد تحدي لعبة تعليمية (واجب)
        </h3>
        <p className="text-neutral-500">
          قوالب قابلة لإعادة الاستخدام للقرآن والعربية (ترتيب / توصيل / اختبار)
        </p>
      </div>

      {notice && (
        <div
          data-testid={notice.kind === "err" ? "challenge-error" : "challenge-notice"}
          className={`rounded-lg border px-3.5 py-2 ${
            notice.kind === "err"
              ? "border-rose-200 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
          }`}
        >
          {notice.text}
        </div>
      )}

      <div className="grid gap-3 md:grid-cols-2">
        <input
          data-testid="challenge-title-input"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="عنوان التحدي"
          className="rounded-lg border border-neutral-200 px-3 py-2"
          required
        />
        <select
          data-testid="challenge-student-select"
          value={effectiveStudentId}
          onChange={(e) => setStudentId(e.target.value)}
          className="rounded-lg border border-neutral-200 bg-white px-3 py-2"
        >
          <option value="">تدريب حر لجميع الطلبة</option>
          {students.map((st) => (
            <option key={st.user_id} value={st.user_id}>
              {st.first_name} {st.last_name}
            </option>
          ))}
        </select>
        <select
          value={subject}
          onChange={(e) => setSubject(e.target.value as "quran" | "arabic")}
          className="rounded-lg border border-neutral-200 bg-white px-3 py-2"
        >
          <option value="quran">القرآن الكريم</option>
          <option value="arabic">اللغة العربية</option>
        </select>
        <select
          value={template}
          onChange={(e) => setTemplate(e.target.value as MiniGameTemplate)}
          className="rounded-lg border border-neutral-200 bg-white px-3 py-2"
        >
          <option value="sequence">ترتيب التسلسل (sequence)</option>
          <option value="match">توصيل ومطابقة (match)</option>
          <option value="quiz">اختبار سريع (quiz)</option>
        </select>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <input
          type="number"
          min={1}
          max={500}
          value={xpReward}
          onChange={(e) => setXpReward(e.target.value)}
          className="w-28 rounded-lg border border-neutral-200 px-3 py-2"
          placeholder="XP"
        />
        <button
          type="submit"
          data-testid="challenge-assign-btn"
          disabled={createMutation.isPending}
          className="rounded-lg bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
        >
          {createMutation.isPending ? "جارٍ الإرسال..." : "إسناد التحدي"}
        </button>
      </div>
    </form>
  );
}
