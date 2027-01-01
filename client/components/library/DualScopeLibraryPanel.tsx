"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

function isSafeUrl(raw?: string): raw is string {
  if (!raw) return false;
  return /^(https?:\/\/|\/(?!\/))/i.test(raw.trim());
}

export function DualScopeLibraryPanel({
  slug,
  canPublish,
}: {
  slug: string | null;
  canPublish: boolean;
}) {
  const queryClient = useQueryClient();
  const [scope, setScope] = useState<"" | "platform" | "academy">("");
  const [subject, setSubject] = useState<"" | "quran" | "arabic">("");
  const [contentType, setContentType] = useState<"" | "book_pdf" | "article">("");
  const [publishMode, setPublishMode] = useState<"article" | "book_pdf">("article");
  const [pdfFile, setPdfFile] = useState<File | null>(null);
  const [title, setTitle] = useState("");
  const [articleBody, setArticleBody] = useState("");
  const [publishSubject, setPublishSubject] = useState<"quran" | "arabic">("quran");
  const [audience, setAudience] = useState<"all_members" | "teachers_only">("all_members");
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const itemsQuery = useQuery({
    queryKey: queryKeys.libraryItems(slug, scope, subject, contentType),
    queryFn: () =>
      api.listLibraryItems(
        {
          scope: scope || undefined,
          subject_code: subject || undefined,
          content_type: contentType || undefined,
        },
        slug
      ),
  });

  const usageQuery = useQuery({
    queryKey: queryKeys.libraryStorage(slug),
    queryFn: () => api.getLibraryStorageUsage(slug),
    enabled: canPublish,
  });

  const publishMutation = useMutation({
    mutationFn: () => {
      if (publishMode === "book_pdf" && pdfFile) {
        return api.uploadLibraryBookPDF(
          {
            subject_code: publishSubject,
            audience,
            title: title.trim(),
            file: pdfFile,
          },
          slug
        );
      }
      return api.publishLibraryArticle(
        {
          subject_code: publishSubject,
          audience,
          title: title.trim(),
          article_body: articleBody.trim(),
        },
        slug
      );
    },
    onSuccess: (created) => {
      setTitle("");
      setArticleBody("");
      setPdfFile(null);
      setNotice({ kind: "ok", text: `تم نشر «${created.title}» في مكتبة الأكاديمية.` });
      queryClient.invalidateQueries({ queryKey: ["library"] });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر نشر المحتوى.",
      });
    },
  });

  const items = itemsQuery.data?.items ?? [];

  return (
    <div className="space-y-5" data-testid="dual-scope-library-panel">
      {/* Filter Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-neutral-200/80 bg-white p-3.5 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <select
            data-testid="library-filter-scope"
            value={scope}
            onChange={(e) => setScope(e.target.value as "" | "platform" | "academy")}
            className="rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5"
          >
            <option value="">كل المكتبات</option>
            <option value="platform">مكتبة المنصة</option>
            <option value="academy">مكتبة الأكاديمية</option>
          </select>
          <select
            data-testid="library-filter-subject"
            value={subject}
            onChange={(e) => setSubject(e.target.value as "" | "quran" | "arabic")}
            className="rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5"
          >
            <option value="">كل المواد</option>
            <option value="quran">القرآن الكريم</option>
            <option value="arabic">اللغة العربية</option>
          </select>
          <select
            data-testid="library-filter-type"
            value={contentType}
            onChange={(e) => setContentType(e.target.value as "" | "book_pdf" | "article")}
            className="rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5"
          >
            <option value="">كتب ومقالات</option>
            <option value="book_pdf">كتاب PDF</option>
            <option value="article">مقال</option>
          </select>
        </div>

        {canPublish && usageQuery.data && (
          <span className="text-[11px] text-neutral-500" data-testid="library-storage-usage">
            التخزين: {(usageQuery.data.used_bytes / (1024 * 1024)).toFixed(2)} /{" "}
            {(usageQuery.data.quota_bytes / (1024 * 1024)).toFixed(0)} MB
          </span>
        )}
      </div>

      {notice && (
        <div
          data-testid={notice.kind === "err" ? "library-error" : "library-notice"}
          className={`rounded-lg border px-4 py-2 text-xs ${
            notice.kind === "err"
              ? "border-rose-200 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
          }`}
        >
          {notice.text}
        </div>
      )}

      {canPublish && (
        <form
          data-testid="library-publish-form"
          onSubmit={(e) => {
            e.preventDefault();
            if (!title.trim()) return;
            if (publishMode === "article" && !articleBody.trim()) return;
            if (publishMode === "book_pdf" && !pdfFile) return;
            publishMutation.mutate();
          }}
          className="rounded-xl border border-neutral-200/80 bg-white p-4 space-y-3 text-xs"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm font-semibold text-neutral-900">
              إضافة محتوى إلى مكتبة الأكاديمية
            </p>
            <div className="flex items-center gap-1 rounded-lg border border-neutral-200 bg-[#FAFAFA] p-0.5">
              <button
                type="button"
                data-testid="library-mode-article"
                onClick={() => setPublishMode("article")}
                className={`rounded-md px-2.5 py-1 font-medium cursor-pointer ${
                  publishMode === "article" ? "bg-emerald-600 text-white" : "text-neutral-600"
                }`}
              >
                مقال
              </button>
              <button
                type="button"
                data-testid="library-mode-pdf"
                onClick={() => setPublishMode("book_pdf")}
                className={`rounded-md px-2.5 py-1 font-medium cursor-pointer ${
                  publishMode === "book_pdf" ? "bg-emerald-600 text-white" : "text-neutral-600"
                }`}
              >
                كتاب PDF
              </button>
            </div>
          </div>
          <div className="grid gap-2 md:grid-cols-3">
            <input
              data-testid="library-title-input"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={publishMode === "book_pdf" ? "عنوان الكتاب" : "عنوان المقال"}
              className="rounded-lg border border-neutral-200 px-3 py-2"
              required
            />
            <select
              value={publishSubject}
              onChange={(e) => setPublishSubject(e.target.value as "quran" | "arabic")}
              className="rounded-lg border border-neutral-200 bg-white px-3 py-2"
            >
              <option value="quran">القرآن الكريم</option>
              <option value="arabic">اللغة العربية</option>
            </select>
            <select
              data-testid="library-audience-select"
              value={audience}
              onChange={(e) => setAudience(e.target.value as "all_members" | "teachers_only")}
              className="rounded-lg border border-neutral-200 bg-white px-3 py-2"
            >
              <option value="all_members">لجميع الأعضاء</option>
              <option value="teachers_only">للمعلمين فقط</option>
            </select>
          </div>
          {publishMode === "article" ? (
            <textarea
              data-testid="library-body-input"
              value={articleBody}
              onChange={(e) => setArticleBody(e.target.value)}
              rows={2}
              placeholder="محتوى المقال..."
              className="w-full rounded-lg border border-neutral-200 px-3 py-2"
              required
            />
          ) : (
            <input
              data-testid="library-pdf-input"
              type="file"
              accept="application/pdf,.pdf"
              onChange={(e) => setPdfFile(e.target.files?.[0] ?? null)}
              className="block w-full rounded-lg border border-neutral-200 bg-[#FAFAFA] px-3 py-2 text-xs text-neutral-700"
              required
            />
          )}
          <button
            type="submit"
            data-testid="library-publish-btn"
            disabled={publishMutation.isPending}
            className="rounded-lg bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
          >
            {publishMutation.isPending ? "جارٍ النشر..." : "نشر في مكتبة الأكاديمية"}
          </button>
        </form>
      )}

      {/* Items Grid */}
      {itemsQuery.isLoading ? (
        <div className="rounded-xl border border-neutral-200/80 bg-white p-4 text-xs text-neutral-500">
          جارٍ تحميل المكتبة...
        </div>
      ) : items.length === 0 ? (
        <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-6 text-center text-xs text-neutral-500">
          لا توجد عناصر مطابقة في المكتبة.
        </div>
      ) : (
        <div className="grid gap-3 md:grid-cols-2">
          {items.map((item) => (
            <div
              key={item.id}
              data-testid={`library-item-${item.id}`}
              className="rounded-xl border border-neutral-200/80 bg-white p-4 space-y-2 text-xs"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="rounded-full bg-neutral-100 px-2 py-0.5 text-[10px] font-medium text-neutral-700">
                  {item.scope === "platform" ? "مكتبة المنصة" : "مكتبة الأكاديمية"} ·{" "}
                  {item.content_type === "book_pdf" ? "PDF" : "مقال"}
                </span>
                {item.audience === "teachers_only" && (
                  <span className="rounded-full bg-amber-50 px-2 py-0.5 text-[10px] font-medium text-amber-800">
                    للمعلمين فقط
                  </span>
                )}
              </div>
              <p className="text-sm font-semibold text-neutral-900">{item.title}</p>
              {item.description && <p className="text-neutral-500">{item.description}</p>}
              {item.article_body && <p className="text-neutral-700">{item.article_body}</p>}
              {item.content_type === "book_pdf" && isSafeUrl(item.file_url) && (
                <a
                  href={item.file_url}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-block text-emerald-700 underline"
                >
                  فتح الكتاب (PDF)
                </a>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
