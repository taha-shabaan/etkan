"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api, type GamificationChallengeView } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

const BADGE_LABELS: Record<string, string> = {
  first_challenge: "أول تحدٍ مكتمل",
  xp_100: "100 نقطة خبرة",
  xp_250: "250 نقطة خبرة",
  streak_3: "مواظبة 3 أيام",
  streak_7: "مواظبة أسبوع كامل",
};

const TEMPLATE_LABELS: Record<string, string> = {
  sequence: "ترتيب التسلسل",
  match: "توصيل ومطابقة",
  quiz: "اختبار سريع",
};

export function LiveGamificationPanel({
  slug,
  studentId,
}: {
  slug: string | null;
  studentId?: string;
}) {
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [pseudonymDraft, setPseudonymDraft] = useState("");

  const profileQuery = useQuery({
    queryKey: queryKeys.gamificationProfile(slug, studentId),
    queryFn: () => api.getGamificationProfile(studentId, slug),
  });

  const challengesQuery = useQuery({
    queryKey: queryKeys.gamificationChallenges(slug),
    queryFn: () => api.listGamificationChallenges(undefined, slug),
  });

  const leaderboardQuery = useQuery({
    queryKey: queryKeys.gamificationLeaderboard(slug),
    queryFn: () => api.getGamificationLeaderboard(slug),
  });

  const completeMutation = useMutation({
    mutationFn: (ch: GamificationChallengeView) =>
      api.completeGamificationChallenge(ch.id, 100, slug),
    onSuccess: (res) => {
      setNotice({
        kind: "ok",
        text: res.already_awarded
          ? "تم إكمال هذا التحدي سابقاً — لا تُحتسب النقاط مرتين."
          : `أحسنت! ربحت +${res.xp_awarded} XP · إجمالي نقاطك: ${res.profile.total_xp} XP`,
      });
      queryClient.invalidateQueries({ queryKey: queryKeys.gamificationProfile(slug, studentId) });
      queryClient.invalidateQueries({ queryKey: queryKeys.gamificationLeaderboard(slug) });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر حفظ إكمال التحدي.",
      });
    },
  });

  const privacyMutation = useMutation({
    mutationFn: (mode: "real_name" | "pseudonym") =>
      api.updateGamificationPrivacy(
        {
          student_id: studentId,
          leaderboard_opt_in: profileQuery.data?.leaderboard_opt_in ?? true,
          display_mode: mode,
          pseudonym: pseudonymDraft.trim() || profileQuery.data?.pseudonym || "",
        },
        slug
      ),
    onSuccess: (updated) => {
      setNotice({
        kind: "ok",
        text:
          updated.display_mode === "pseudonym"
            ? `يظهر اسمك في لوحة المتصدرين كـ: ${updated.pseudonym}`
            : "تم إظهار الاسم الحقيقي في لوحة المتصدرين.",
      });
      queryClient.invalidateQueries({ queryKey: queryKeys.gamificationProfile(slug, studentId) });
      queryClient.invalidateQueries({ queryKey: queryKeys.gamificationLeaderboard(slug) });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر تحديث خصوصية لوحة المتصدرين.",
      });
    },
  });

  const profile = profileQuery.data;
  const challenges = challengesQuery.data?.challenges ?? [];
  const leaderboard = leaderboardQuery.data?.leaderboard ?? [];

  return (
    <div className="space-y-5" data-testid="live-gamification-panel">
      {/* XP / Level / Streak / Badges Header */}
      <div className="grid gap-3 sm:grid-cols-4">
        <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
          <p className="text-[11px] text-neutral-500">نقاط الخبرة (XP)</p>
          <p className="mt-1 text-xl font-semibold text-emerald-700" data-testid="gamification-xp">
            {profile?.total_xp ?? 0}
          </p>
        </div>
        <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
          <p className="text-[11px] text-neutral-500">المستوى</p>
          <p className="mt-1 text-xl font-semibold text-neutral-900" data-testid="gamification-level">
            {profile?.level ?? 1}
          </p>
        </div>
        <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
          <p className="text-[11px] text-neutral-500">سلسلة المواظبة</p>
          <p className="mt-1 text-xl font-semibold text-amber-700" data-testid="gamification-streak">
            {profile?.current_streak ?? 0} يوم
          </p>
        </div>
        <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
          <p className="text-[11px] text-neutral-500">الشارات</p>
          <div className="mt-1 flex flex-wrap gap-1">
            {(profile?.badges ?? []).length === 0 ? (
              <span className="text-xs text-neutral-400">لا توجد بعد</span>
            ) : (
              profile!.badges.map((b) => (
                <span
                  key={b.code}
                  className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-medium text-emerald-800"
                >
                  ★ {BADGE_LABELS[b.code] ?? b.code}
                </span>
              ))
            )}
          </div>
        </div>
      </div>

      {notice && (
        <div
          data-testid={notice.kind === "err" ? "gamification-error" : "gamification-notice"}
          className={`rounded-lg border px-4 py-2 text-xs ${
            notice.kind === "err"
              ? "border-rose-200 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
          }`}
        >
          {notice.text}
        </div>
      )}

      {/* Assigned Homework & Free Practice Challenges */}
      <div className="space-y-3">
        <h2 className="text-sm font-semibold text-neutral-900">
          التحديات المسندة والتدريب الحر
        </h2>
        {challengesQuery.isLoading ? (
          <div className="rounded-xl border border-neutral-200/80 bg-white p-4 text-xs text-neutral-500">
            جارٍ تحميل التحديات...
          </div>
        ) : challenges.length === 0 ? (
          <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-6 text-center text-xs text-neutral-500">
            لا توجد تحديات متاحة حالياً.
          </div>
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {challenges.map((ch) => (
              <div
                key={ch.id}
                data-testid={`challenge-card-${ch.id}`}
                className="flex flex-col justify-between gap-3 rounded-xl border border-neutral-200/80 bg-white p-4 text-xs"
              >
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="rounded-full bg-neutral-100 px-2 py-0.5 text-[10px] font-medium text-neutral-700">
                      {TEMPLATE_LABELS[ch.template] ?? ch.template} · {ch.subject_code}
                    </span>
                    <span className="font-semibold text-emerald-700">+{ch.xp_reward} XP</span>
                  </div>
                  <p className="text-sm font-semibold text-neutral-900">{ch.title}</p>
                  <p className="text-[11px] text-neutral-500">
                    {ch.is_practice ? "تدريب حر" : "واجب من المعلم"}
                  </p>
                </div>
                <button
                  type="button"
                  data-testid={`challenge-complete-${ch.id}`}
                  disabled={completeMutation.isPending}
                  onClick={() => completeMutation.mutate(ch)}
                  className="rounded-lg bg-emerald-600 px-3 py-2 font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
                >
                  إكمال التحدي الآن
                </button>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Leaderboard Privacy Toggle + Standings */}
      <div className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold text-neutral-900">
              لوحة المتصدرين والخصوصية
            </h3>
            <p className="text-xs text-neutral-500">
              اختر الظهور باسمك الحقيقي أو باسم مستعار لحماية خصوصية الطالب
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <input
              data-testid="leaderboard-pseudonym-input"
              value={pseudonymDraft}
              onChange={(e) => setPseudonymDraft(e.target.value)}
              placeholder={profile?.pseudonym || "الاسم المستعار"}
              className="rounded-lg border border-neutral-200 px-3 py-1.5 outline-none focus:border-emerald-400"
            />
            <button
              type="button"
              data-testid="leaderboard-mode-pseudonym"
              disabled={privacyMutation.isPending}
              onClick={() => privacyMutation.mutate("pseudonym")}
              className={`rounded-lg border px-3 py-1.5 font-medium cursor-pointer disabled:opacity-50 ${
                profile?.display_mode === "pseudonym"
                  ? "border-emerald-600 bg-emerald-600 text-white"
                  : "border-neutral-200 text-neutral-700"
              }`}
            >
              اسم مستعار
            </button>
            <button
              type="button"
              data-testid="leaderboard-mode-real"
              disabled={privacyMutation.isPending}
              onClick={() => privacyMutation.mutate("real_name")}
              className={`rounded-lg border px-3 py-1.5 font-medium cursor-pointer disabled:opacity-50 ${
                profile?.display_mode === "real_name"
                  ? "border-emerald-600 bg-emerald-600 text-white"
                  : "border-neutral-200 text-neutral-700"
              }`}
            >
              الاسم الحقيقي
            </button>
          </div>
        </div>

        <div className="divide-y divide-neutral-100 text-xs" data-testid="leaderboard-list">
          {leaderboard.length === 0 ? (
            <p className="py-2 text-neutral-400">لا توجد نتائج في لوحة المتصدرين بعد.</p>
          ) : (
            leaderboard.map((row) => (
              <div key={row.student_id} className="flex items-center justify-between py-2.5">
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-neutral-400">#{row.rank}</span>
                  <span className="font-medium text-neutral-900">{row.display_name}</span>
                </div>
                <span className="font-semibold text-emerald-700">{row.total_xp} XP</span>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}
