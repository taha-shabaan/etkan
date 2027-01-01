"use client";

import { useState } from "react";
import { IconCheck } from "@/app/dashboard/_prototype/icons";

interface MiniGamesProps {
  onWin: (template: "sequence" | "match" | "quiz", xp: number) => void;
}

// 1. Sequence Builder (Quran Ayah Order)
const CORRECT_SEQ = [
  "تَبَارَكَ الَّذِي بِيَدِهِ الْمُلْكُ",
  "وَهُوَ عَلَىٰ كُلِّ شَيْءٍ قَدِيرٌ",
  "الَّذِي خَلَقَ الْمَوْتَ وَالْحَيَاةَ",
  "لِيَبْلُوَكُمْ أَيُّكُمْ أَحْسَنُ عَمَلًا",
];
const SHUFFLED_SEQ = [
  CORRECT_SEQ[2],
  CORRECT_SEQ[0],
  CORRECT_SEQ[3],
  CORRECT_SEQ[1],
];

// 2. Match & Pair (Tajweed Rules & Arabic Vocabulary)
const PAIRS = [
  { id: "p1", left: "قلقلة", right: "قُلْ هُوَ اللَّهُ أَحَدٌ (د)" },
  { id: "p2", left: "إدغام بغنة", right: "مَن يَعْمَلْ" },
  { id: "p3", left: "إظهار حلقي", right: "مِنْ خَوْفٍ" },
  { id: "p4", left: "كلمة «تَبَارَكَ»", right: "تعالى وعظُم وكثر خيره" },
];
const RIGHT_SHUFFLED = [PAIRS[2], PAIRS[0], PAIRS[3], PAIRS[1]];

// 3. Speed Quiz / Fill-in-the-Blank
const QUESTIONS = [
  {
    q: "أكمل الآية: ﴿عَمَّ يَتَسَاءَلُونَ ۝ عَنِ النَّبَإِ .....﴾",
    options: ["الْعَظِيمِ", "الْكَرِيمِ", "الْحَكِيمِ"],
    answer: 0,
  },
  {
    q: "ما هو الجمع الصحيح لكلمة «كِتَاب» في اللغة العربية؟",
    options: ["كُتُب", "كَاتِبُون", "مَكَاتِب"],
    answer: 0,
  },
  {
    q: "كم عدد حروف الإظهار الحلقي في أحكام النون الساكنة؟",
    options: ["٤ حروف", "٦ حروف", "٨ حروف"],
    answer: 1,
  },
];

export function MiniGamesPlayable({ onWin }: MiniGamesProps) {
  const [activeGame, setActiveGame] = useState<"sequence" | "match" | "quiz">(
    "sequence"
  );

  // Sequence state
  const [picked, setPicked] = useState<string[]>([]);
  const [seqStatus, setSeqStatus] = useState<"playing" | "wrong" | "won">("playing");

  // Match state
  const [selectedLeft, setSelectedLeft] = useState<string | null>(null);
  const [matchedIds, setMatchedIds] = useState<string[]>([]);
  const [wrongPair, setWrongPair] = useState(false);

  // Quiz state
  const [qIndex, setQIndex] = useState(0);
  const [score, setScore] = useState(0);
  const [quizDone, setQuizDone] = useState(false);

  const pickSegment = (seg: string) => {
    if (seqStatus === "won" || picked.includes(seg)) return;
    const next = [...picked, seg];
    setPicked(next);
    setSeqStatus("playing");
    if (next.length === CORRECT_SEQ.length) {
      const ok = next.every((val, i) => val === CORRECT_SEQ[i]);
      if (ok) {
        setSeqStatus("won");
        onWin("sequence", 60);
      } else {
        setSeqStatus("wrong");
      }
    }
  };

  const handleMatchRight = (pairId: string) => {
    if (!selectedLeft || matchedIds.includes(pairId)) return;
    if (selectedLeft === pairId) {
      const next = [...matchedIds, pairId];
      setMatchedIds(next);
      setSelectedLeft(null);
      setWrongPair(false);
      if (next.length === PAIRS.length) {
        onWin("match", 50);
      }
    } else {
      setWrongPair(true);
      setTimeout(() => setWrongPair(false), 600);
    }
  };

  const answerQuiz = (optIndex: number) => {
    const isRight = optIndex === QUESTIONS[qIndex].answer;
    const nextScore = isRight ? score + 1 : score;
    setScore(nextScore);
    if (qIndex + 1 < QUESTIONS.length) {
      setQIndex(qIndex + 1);
    } else {
      setQuizDone(true);
      onWin("quiz", nextScore === QUESTIONS.length ? 40 : 25);
    }
  };

  return (
    <div className="space-y-5">
      {/* Template Tabs */}
      <div className="grid gap-2.5 sm:grid-cols-3 text-xs">
        {(
          [
            ["sequence", "١. ترتيب الآيات", "Sequence Builder · +60 XP"],
            ["match", "٢. توصيل التجويد والمعاني", "Match & Pair · +50 XP"],
            ["quiz", "٣. اختبار سريع", "Fill-in-the-Blank · +40 XP"],
          ] as const
        ).map(([key, title, sub]) => (
          <button
            key={key}
            type="button"
            onClick={() => setActiveGame(key)}
            className={`rounded-xl border px-4 py-3 text-start transition cursor-pointer ${
              activeGame === key
                ? "border-neutral-900 bg-white shadow-xs"
                : "border-neutral-200/80 bg-white/70 hover:border-neutral-300"
            }`}
          >
            <p className="font-semibold text-neutral-950">{title}</p>
            <p className="mt-0.5 text-[11px] text-neutral-400">{sub}</p>
          </button>
        ))}
      </div>

      {/* GAME 1: Sequence Builder */}
      {activeGame === "sequence" && (
        <div className="rounded-2xl border border-neutral-200/80 bg-white p-6 space-y-5">
          <div className="flex items-center justify-between">
            <div>
              <h3 className="text-base font-semibold text-neutral-950">
                رتّب بداية سورة الملك بالترتيب الصحيح
              </h3>
              <p className="text-xs text-neutral-500">
                اضغط على المقاطع بالترتيب من الأول للأخير
              </p>
            </div>
            <button
              type="button"
              onClick={() => {
                setPicked([]);
                setSeqStatus("playing");
              }}
              className="text-xs text-neutral-500 hover:text-neutral-900 cursor-pointer"
            >
              إعادة المحاولة
            </button>
          </div>

          {/* Assembled Slots */}
          <div className="min-h-[76px] rounded-xl border border-dashed border-neutral-300 bg-[#FAFAFA] p-4 flex flex-wrap gap-2">
            {picked.length === 0 ? (
              <span className="text-xs text-neutral-400">
                اختر المقطع الأول من الأسفل...
              </span>
            ) : (
              picked.map((seg, i) => (
                <span
                  key={seg}
                  className={`rounded-lg px-3 py-2 text-sm font-medium ${
                    seqStatus === "won"
                      ? "bg-emerald-600 text-white"
                      : seqStatus === "wrong"
                        ? "bg-rose-100 text-rose-800"
                        : "bg-neutral-900 text-white"
                  }`}
                >
                  {i + 1}. {seg}
                </span>
              ))
            )}
          </div>

          {/* Choices */}
          <div className="grid gap-2 sm:grid-cols-2">
            {SHUFFLED_SEQ.map((seg) => {
              const used = picked.includes(seg);
              return (
                <button
                  key={seg}
                  type="button"
                  disabled={used}
                  onClick={() => pickSegment(seg)}
                  className={`rounded-xl border px-4 py-3 text-start text-sm transition cursor-pointer ${
                    used
                      ? "border-neutral-100 bg-neutral-50 text-neutral-300 cursor-not-allowed"
                      : "border-neutral-200 bg-white text-neutral-900 hover:border-emerald-400 hover:bg-emerald-50/40"
                  }`}
                >
                  {seg}
                </button>
              );
            })}
          </div>

          {seqStatus === "won" && (
            <div className="flex items-center gap-2 rounded-xl bg-emerald-50 px-4 py-3 text-xs font-semibold text-emerald-800">
              <IconCheck /> ممتاز! ترتيب الآيات صحيح ١٠٠٪ — حصلت على +60 XP
            </div>
          )}
          {seqStatus === "wrong" && (
            <div className="rounded-xl bg-rose-50 px-4 py-3 text-xs font-medium text-rose-800">
              الترتيب يحتاج مراجعة بسيطة — اضغط «إعادة المحاولة» وجرب مرة ثانية!
            </div>
          )}
        </div>
      )}

      {/* GAME 2: Match & Pair */}
      {activeGame === "match" && (
        <div className="rounded-2xl border border-neutral-200/80 bg-white p-6 space-y-5">
          <div className="flex items-center justify-between">
            <div>
              <h3 className="text-base font-semibold text-neutral-950">
                وصّل كل حكم تجويد أو كلمة بالمثال المناسب
              </h3>
              <p className="text-xs text-neutral-500">
                اختر عنصراً من اليمين ثم اضغط على ما يطابقه من اليسار
              </p>
            </div>
            <button
              type="button"
              onClick={() => {
                setMatchedIds([]);
                setSelectedLeft(null);
              }}
              className="text-xs text-neutral-500 hover:text-neutral-900 cursor-pointer"
            >
              إعادة
            </button>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              {PAIRS.map((p) => {
                const done = matchedIds.includes(p.id);
                const selected = selectedLeft === p.id;
                return (
                  <button
                    key={p.id}
                    type="button"
                    disabled={done}
                    onClick={() => setSelectedLeft(p.id)}
                    className={`w-full rounded-xl border px-4 py-3 text-start text-sm font-medium transition cursor-pointer ${
                      done
                        ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                        : selected
                          ? "border-neutral-900 bg-neutral-900 text-white"
                          : "border-neutral-200 bg-white hover:border-neutral-400"
                    }`}
                  >
                    {done ? "✓ " : ""}
                    {p.left}
                  </button>
                );
              })}
            </div>

            <div className="space-y-2">
              {RIGHT_SHUFFLED.map((p) => {
                const done = matchedIds.includes(p.id);
                return (
                  <button
                    key={p.id}
                    type="button"
                    disabled={done || !selectedLeft}
                    onClick={() => handleMatchRight(p.id)}
                    className={`w-full rounded-xl border px-4 py-3 text-start text-sm transition cursor-pointer ${
                      done
                        ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                        : wrongPair
                          ? "border-rose-300 bg-rose-50"
                          : "border-neutral-200 bg-[#FAFAFA] hover:border-emerald-400 hover:bg-emerald-50/40 disabled:opacity-60"
                    }`}
                  >
                    {p.right}
                  </button>
                );
              })}
            </div>
          </div>

          {matchedIds.length === PAIRS.length && (
            <div className="flex items-center gap-2 rounded-xl bg-emerald-50 px-4 py-3 text-xs font-semibold text-emerald-800">
              <IconCheck /> رائع! تم توصيل كل البطاقات بنجاح — حصلت على +50 XP
            </div>
          )}
        </div>
      )}

      {/* GAME 3: Speed Quiz */}
      {activeGame === "quiz" && (
        <div className="rounded-2xl border border-neutral-200/80 bg-white p-6 space-y-5">
          {!quizDone ? (
            <>
              <div className="flex items-center justify-between text-xs text-neutral-400">
                <span>
                  سؤال {qIndex + 1} من {QUESTIONS.length}
                </span>
                <span>النتيجة الحالية: {score}</span>
              </div>
              <h3 className="text-base font-semibold text-neutral-950">
                {QUESTIONS[qIndex].q}
              </h3>
              <div className="grid gap-2.5 sm:grid-cols-3">
                {QUESTIONS[qIndex].options.map((opt, idx) => (
                  <button
                    key={opt}
                    type="button"
                    onClick={() => answerQuiz(idx)}
                    className="rounded-xl border border-neutral-200 bg-white px-4 py-3 text-sm font-medium text-neutral-900 transition hover:border-emerald-500 hover:bg-emerald-50/50 cursor-pointer"
                  >
                    {opt}
                  </button>
                ))}
              </div>
            </>
          ) : (
            <div className="space-y-3 text-center py-4">
              <p className="text-lg font-semibold text-emerald-800">
                انتهى الاختبار! نتيجتك {score} من {QUESTIONS.length}
              </p>
              <button
                type="button"
                onClick={() => {
                  setQIndex(0);
                  setScore(0);
                  setQuizDone(false);
                }}
                className="rounded-lg bg-neutral-900 px-4 py-2 text-xs font-medium text-white cursor-pointer"
              >
                إعادة الاختبار
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
