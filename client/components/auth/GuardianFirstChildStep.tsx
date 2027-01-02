"use client";

import { useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

export function GuardianFirstChildStep({
  slug,
  locale,
  onDone,
}: {
  slug: string | null;
  locale: "ar" | "en";
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const isAR = locale === "ar";

  const [firstName, setFirstName] = useState("");
  const [lastName, setLastName] = useState("");
  const [username, setUsername] = useState("");
  const [pin, setPin] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const createMutation = useMutation({
    mutationFn: () =>
      api.createChildProfile(
        {
          first_name: firstName.trim(),
          last_name: lastName.trim(),
          username: username.trim().toLowerCase(),
          pin: pin.trim(),
          relationship: "parent",
        },
        slug
      ),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.guardianChildren(slug) });
      onDone();
    },
    onError: (err) => {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : isAR
            ? "تعذّر إنشاء ملف الطفل حالياً."
            : "Could not create child profile right now."
      );
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setErrorMsg(null);
    if (pin.trim().length < 4 || pin.trim().length > 6) {
      setErrorMsg(
        isAR
          ? "رمز الدخول (PIN) يجب أن يتكون من 4 إلى 6 أرقام."
          : "PIN must be 4 to 6 digits."
      );
      return;
    }
    createMutation.mutate();
  };

  return (
    <form
      onSubmit={handleSubmit}
      data-testid="guardian-first-child-step"
      className="space-y-4"
    >
      <div className="rounded-lg border border-emerald-200/80 bg-emerald-50/70 px-3.5 py-2.5 text-xs text-emerald-950">
        {isAR
          ? "تم إنشاء حساب ولي الأمر بنجاح. أضف ملف طفلك الأول الآن بدون الحاجة لبريد إلكتروني، أو تخطَّ هذه الخطوة وأضفه لاحقاً من لوحتك."
          : "Your Guardian account is ready. Add your first email-less Child Profile now, or skip and add children later from your portal."}
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label
            htmlFor="first-child-first-name"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "الاسم الأول للطفل" : "Child first name"}
          </label>
          <input
            id="first-child-first-name"
            data-testid="first-child-first-name"
            type="text"
            required
            value={firstName}
            onChange={(e) => setFirstName(e.target.value)}
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>
        <div>
          <label
            htmlFor="first-child-last-name"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "اسم العائلة" : "Last name"}
          </label>
          <input
            id="first-child-last-name"
            data-testid="first-child-last-name"
            type="text"
            required
            value={lastName}
            onChange={(e) => setLastName(e.target.value)}
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label
            htmlFor="first-child-username"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "اسم مستخدم الطفل" : "Child username"}
          </label>
          <input
            id="first-child-username"
            data-testid="first-child-username"
            type="text"
            dir="ltr"
            required
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            placeholder="youssef_1"
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 font-mono text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>
        <div>
          <label
            htmlFor="first-child-pin"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "رمز الدخول (4-6 أرقام)" : "PIN (4–6 digits)"}
          </label>
          <input
            id="first-child-pin"
            data-testid="first-child-pin"
            type="text"
            dir="ltr"
            inputMode="numeric"
            required
            minLength={4}
            maxLength={6}
            value={pin}
            onChange={(e) => setPin(e.target.value.replace(/\D/g, "").slice(0, 6))}
            placeholder="1234"
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 font-mono text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>
      </div>

      {errorMsg && (
        <div
          role="alert"
          data-testid="first-child-error"
          className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800"
        >
          {errorMsg}
        </div>
      )}

      <div className="flex flex-col gap-2 pt-1">
        <button
          type="submit"
          data-testid="first-child-submit"
          disabled={createMutation.isPending}
          className="flex w-full items-center justify-center rounded-lg bg-emerald-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
        >
          {createMutation.isPending
            ? isAR
              ? "جارٍ الحفظ..."
              : "Saving..."
            : isAR
              ? "حفظ ملف الطفل والدخول للوحة"
              : "Save Child Profile & Continue"}
        </button>
        <button
          type="button"
          data-testid="first-child-skip"
          onClick={onDone}
          className="w-full rounded-lg border border-neutral-200 bg-white px-4 py-2 text-xs font-medium text-neutral-600 transition hover:bg-neutral-50 cursor-pointer"
        >
          {isAR ? "تخطي الآن والدخول للوحة ولي الأمر" : "Skip for now & open portal"}
        </button>
      </div>
    </form>
  );
}
