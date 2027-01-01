"use client";

// THROWAWAY PROTOTYPE STORE — purely in-memory across client-side routes
// (/dashboard, /teachers, /student). Resets on full browser reload.

import { useSyncExternalStore } from "react";

export type PermissionKey =
  | "groups.view_own"
  | "groups.view_all"
  | "groups.manage"
  | "sessions.conduct"
  | "sessions.attendance"
  | "logs.recitation"
  | "students.view_own"
  | "students.view_all"
  | "students.invite"
  | "teachers.manage"
  | "roles.manage"
  | "chat.own"
  | "chat.moderate_all"
  | "library.read"
  | "library.publish"
  | "games.assign"
  | "tuition.view"
  | "tuition.manage"
  | "saas.billing";

export interface PermissionDef {
  key: PermissionKey;
  label: string;
  desc: string;
  group:
    | "الحلقات والجلسات"
    | "الطلبة وأولياء الأمور"
    | "الفريق والأدوار"
    | "المحادثات والمكتبة"
    | "الألعاب والمصاريف";
}

export const PERMISSION_CATALOG: PermissionDef[] = [
  {
    key: "groups.view_own",
    label: "عرض حلقاته فقط",
    desc: "رؤية الحلقات والطلبة المعيّنين للمدرس فقط (عزل كامل)",
    group: "الحلقات والجلسات",
  },
  {
    key: "groups.view_all",
    label: "عرض كل حلقات الأكاديمية",
    desc: "رؤية جداول وحلقات جميع المدرسين داخل الأكاديمية",
    group: "الحلقات والجلسات",
  },
  {
    key: "groups.manage",
    label: "إنشاء وتعديل الحلقات (ClassGroups)",
    desc: "إضافة حلقة فردية أو مجموعة وتحديد سعتها (1..N) وإعادة تعيين مدرسها",
    group: "الحلقات والجلسات",
  },
  {
    key: "sessions.conduct",
    label: "إدارة الحصص وروابط Zoom/Meet",
    desc: "جدولة الجلسات وربط Zoom أو Google Meet أو وضع لينك يدوي",
    group: "الحلقات والجلسات",
  },
  {
    key: "sessions.attendance",
    label: "تسجيل الحضور والغياب",
    desc: "تحديد حضور كل طالب على حدة وخصم رصيد باقات الحصص",
    group: "الحلقات والجلسات",
  },
  {
    key: "logs.recitation",
    label: "تسجيل التسميع وتقييم العربي",
    desc: "إدخال السجل الثلاثي للقرآن (جديد/قريبة/بعيدة) أو تقييم المهارات الأربع للعربي",
    group: "الحلقات والجلسات",
  },
  {
    key: "students.view_own",
    label: "عرض طلبته فقط",
    desc: "الاطلاع على ملفات وتقدم الطلبة المسجلين معه فقط",
    group: "الطلبة وأولياء الأمور",
  },
  {
    key: "students.view_all",
    label: "عرض جميع طلبة الأكاديمية",
    desc: "الوصول الكامل لقائمة طلبة الأكاديمية وأولياء الأمور",
    group: "الطلبة وأولياء الأمور",
  },
  {
    key: "students.invite",
    label: "دعوة طلبة وإنشاء ملفات أطفال",
    desc: "توليد روابط دعوة وإنشاء Child Profiles بـ Username + PIN",
    group: "الطلبة وأولياء الأمور",
  },
  {
    key: "teachers.manage",
    label: "إدارة المدرسين",
    desc: "دعوة مدرسين جدد وتعطيل أو إعادة تعيين حلقاتهم عند المغادرة",
    group: "الفريق والأدوار",
  },
  {
    key: "roles.manage",
    label: "إدارة الأدوار والصلاحيات",
    desc: "إنشاء Custom Roles وتعديل صلاحيات الأدوار وتوزيعها على الأعضاء",
    group: "الفريق والأدوار",
  },
  {
    key: "chat.own",
    label: "المحادثة مع طلبته وأولياء الأمور",
    desc: "شات نصي وفويس نوت ضمن الحلقات المعيّنة له",
    group: "المحادثات والمكتبة",
  },
  {
    key: "chat.moderate_all",
    label: "الإشراف على كل محادثات الأكاديمية",
    desc: "صلاحية المراجعة والأمان لمتابعة محادثات الأطفال والمدرسين",
    group: "المحادثات والمكتبة",
  },
  {
    key: "library.read",
    label: "تصفح المكتبة",
    desc: "قراءة كتب ومقالات مكتبة إتقان ومكتبة الأكاديمية",
    group: "المحادثات والمكتبة",
  },
  {
    key: "library.publish",
    label: "النشر في مكتبة الأكاديمية",
    desc: "رفع ملفات PDF وكتابة مقالات وتحديد جمهورها",
    group: "المحادثات والمكتبة",
  },
  {
    key: "games.assign",
    label: "إرسال تحديات ألعاب للطلبة",
    desc: "تعيين Mini-Games كواجبات للقرآن أو العربية",
    group: "الألعاب والمصاريف",
  },
  {
    key: "tuition.view",
    label: "عرض سجل المصاريف (Tuition Ledger)",
    desc: "متابعة حالة سداد الطلبة وباقات الحصص",
    group: "الألعاب والمصاريف",
  },
  {
    key: "tuition.manage",
    label: "تعديل وتسجيل المدفوعات",
    desc: "تسجيل الدفع اليدوي وتجديد باقات الحصص وإرسال تذكيرات واتساب",
    group: "الألعاب والمصاريف",
  },
  {
    key: "saas.billing",
    label: "إدارة اشتراك إتقان (SaaS Plan)",
    desc: "ترقية الباقة وإدارة الدفع عبر Paymob/Stripe",
    group: "الألعاب والمصاريف",
  },
];

export interface AcademyRole {
  id: string;
  name: string;
  code: string;
  description: string;
  isBuiltIn: boolean;
  isLocked?: boolean; // Owner role cannot lose permissions or be deleted
  permissions: PermissionKey[];
}

export interface AcademyMember {
  id: string;
  name: string;
  email: string;
  roleIds: string[];
  specialty?: string;
}

export interface TeacherSessionItem {
  id: string;
  groupName: string;
  subject: "quran" | "arabic";
  capacity: number;
  timeLabel: string;
  studentTimeLabel: string;
  provider: "Zoom" | "Google Meet" | "لينك يدوي";
  meetingUrl: string;
  isLive?: boolean;
  attendees: {
    studentId: string;
    name: string;
    isChild: boolean;
    guardian?: string;
    status: "حاضر" | "غائب" | "بعذر" | "لم يُسجل";
    packLeft?: number;
  }[];
  quranLog?: {
    sabaq: string;
    sabaqi: string;
    manzil: string;
    rating: "ممتاز" | "جيد جداً" | "يحتاج مراجعة";
    tajweedNote: string;
    savedAt?: string;
  };
  arabicLog?: {
    unit: string;
    reading: number;
    listening: number;
    speaking: number;
    writing: number;
    deck: string;
    savedAt?: string;
  };
}

export interface StudentProtoProfile {
  id: string;
  name: string;
  isChild: boolean;
  ageLabel: string;
  guardianName?: string;
  loginHint: string;
  level: number;
  xp: number;
  streakDays: number;
  badges: string[];
  nextSession: {
    groupName: string;
    teacher: string;
    subject: "quran" | "arabic";
    timeLabel: string;
    provider: "Zoom" | "Google Meet";
    meetingUrl: string;
    isLive?: boolean;
  };
  hifzSummary: {
    currentSurah: string;
    sabaq: string;
    sabaqi: string;
    manzil: string;
    lastRating: string;
    teacherNote: string;
  };
  arabicSummary: {
    currentUnit: string;
    masteredWords: number;
    totalWords: number;
  };
  assignedChallenges: {
    id: string;
    title: string;
    template: "sequence" | "match" | "quiz";
    subject: "quran" | "arabic";
    xpReward: number;
    completed: boolean;
  }[];
}

export interface EtkanProtoStoreState {
  roles: AcademyRole[];
  members: AcademyMember[];
  activeTeacherMemberId: string; // Which teacher we are previewing on /teachers
  teacherSessions: TeacherSessionItem[];
  students: StudentProtoProfile[];
  activeStudentId: string;
  leaderboardOptIn: boolean;
  lastEvent: string | null;
}

const ALL_PERMS = PERMISSION_CATALOG.map((p) => p.key);

let storeState: EtkanProtoStoreState = {
  roles: [
    {
      id: "role_owner",
      name: "مالك الأكاديمية",
      code: "Academy Owner",
      description: "صلاحية كاملة على الأكاديمية والاشتراك؛ لا يمكن حذفه أو تقليص صلاحياته.",
      isBuiltIn: true,
      isLocked: true,
      permissions: ALL_PERMS,
    },
    {
      id: "role_manager",
      name: "مدير الأكاديمية",
      code: "Academy Manager",
      description: "يدير المدرسين والطلبة والحلقات والمصاريف دون التحكم في اشتراك إتقان.",
      isBuiltIn: true,
      permissions: [
        "groups.view_all",
        "groups.manage",
        "students.view_all",
        "students.invite",
        "teachers.manage",
        "chat.moderate_all",
        "library.read",
        "library.publish",
        "tuition.view",
        "tuition.manage",
      ],
    },
    {
      id: "role_teacher",
      name: "مدرس",
      code: "Teacher",
      description: "يدير حصصه وطلبته المعزولين فقط، ويسجل التسميع والتقييم.",
      isBuiltIn: true,
      permissions: [
        "groups.view_own",
        "sessions.conduct",
        "sessions.attendance",
        "logs.recitation",
        "students.view_own",
        "chat.own",
        "library.read",
        "games.assign",
      ],
    },
    {
      id: "role_guardian",
      name: "ولي أمر",
      code: "Guardian",
      description: "يتابع مواعيد وتقدم ومصاريف أطفاله ويطّلع تلقائياً على شات المدرس مع طفله.",
      isBuiltIn: true,
      permissions: ["groups.view_own", "chat.own", "library.read", "tuition.view"],
    },
    {
      id: "role_student",
      name: "طالب",
      code: "Student",
      description: "يحضر حلقاته اللايف ويحل واجباته ويلعب الألعاب التعليمية.",
      isBuiltIn: true,
      permissions: ["groups.view_own", "chat.own", "library.read"],
    },
    {
      id: "role_tajweed_sup",
      name: "مشرف تجويد",
      code: "Custom Role",
      description: "دور مخصص: يراجع حلقات القرآن وينشر كتب ومقالات التجويد في المكتبة.",
      isBuiltIn: false,
      permissions: [
        "groups.view_all",
        "students.view_all",
        "logs.recitation",
        "library.read",
        "library.publish",
      ],
    },
    {
      id: "role_accountant",
      name: "محاسب مصاريف",
      code: "Custom Role",
      description: "دور مخصص: يتابع سجل مصاريف الطلبة ويسجل السداد دون الدخول للشات أو التسميع.",
      isBuiltIn: false,
      permissions: ["students.view_all", "tuition.view", "tuition.manage"],
    },
  ],
  members: [
    {
      id: "mem_ahmad",
      name: "أ. أحمد منصور",
      email: "ahmad@alnoor.etkan.com",
      roleIds: ["role_owner", "role_teacher"],
      specialty: "حفظ وتجويد · الأزهر",
    },
    {
      id: "mem_salma",
      name: "أ. سلمى عادل",
      email: "salma@alnoor.etkan.com",
      roleIds: ["role_teacher"],
      specialty: "قرآن ولغة عربية (نور البيان)",
    },
    {
      id: "mem_karim",
      name: "أ. كريم عبد الله",
      email: "karim@alnoor.etkan.com",
      roleIds: ["role_teacher", "role_tajweed_sup"],
      specialty: "القراءات العشر",
    },
    {
      id: "mem_mona",
      name: "أ. منى سعيد",
      email: "mona@alnoor.etkan.com",
      roleIds: ["role_manager", "role_accountant"],
      specialty: "إدارة تشغيل ومصاريف",
    },
  ],
  activeTeacherMemberId: "mem_salma",
  teacherSessions: [
    {
      id: "ts_1",
      groupName: "حلقة الفجر للحفظ",
      subject: "quran",
      capacity: 5,
      timeLabel: "٤:٣٠ م (القاهرة)",
      studentTimeLabel: "٩:٣٠ ص بتوقيت كندا",
      provider: "Zoom",
      meetingUrl: "https://zoom.us/j/9481203441",
      isLive: true,
      attendees: [
        {
          studentId: "stu_omar",
          name: "عمر حسن",
          isChild: true,
          guardian: "أبو عمر",
          status: "حاضر",
          packLeft: 2,
        },
        {
          studentId: "stu_zaid",
          name: "زيد إبراهيم",
          isChild: true,
          guardian: "أم زيد",
          status: "حاضر",
        },
        {
          studentId: "stu_bilal",
          name: "بلال رامي",
          isChild: true,
          guardian: "رامي س.",
          status: "بعذر",
        },
        {
          studentId: "stu_hamza",
          name: "حمزة نبيل",
          isChild: false,
          status: "حاضر",
        },
      ],
      quranLog: {
        sabaq: "سورة الملك ١–١٠",
        sabaqi: "سورة القلم ١–٣٠",
        manzil: "الجزء ٢٩ (المزمل)",
        rating: "ممتاز",
        tajweedNote: "انتبه لغنة النون المشددة في آية ٤، والقلقلة ممتازة.",
      },
    },
    {
      id: "ts_2",
      groupName: "تأسيس العربية (نور البيان)",
      subject: "arabic",
      capacity: 4,
      timeLabel: "٧:٣٠ م (القاهرة)",
      studentTimeLabel: "٥:٣٠ م بتوقيت لندن",
      provider: "Google Meet",
      meetingUrl: "https://meet.google.com/etk-arb-201",
      attendees: [
        {
          studentId: "stu_amina",
          name: "أمينة فاروق",
          isChild: true,
          guardian: "د. فاروق",
          status: "لم يُسجل",
        },
        {
          studentId: "stu_layla",
          name: "ليلى كريم",
          isChild: true,
          guardian: "كريم م.",
          status: "لم يُسجل",
        },
        {
          studentId: "stu_adam",
          name: "آدم سمير",
          isChild: false,
          status: "لم يُسجل",
        },
      ],
      arabicLog: {
        unit: "الوحدة ٣: التنوين والسكون",
        reading: 88,
        listening: 92,
        speaking: 84,
        writing: 79,
        deck: "أفعال الحياة اليومية (٢٠ كلمة)",
      },
    },
  ],
  students: [
    {
      id: "stu_omar",
      name: "عمر حسن",
      isChild: true,
      ageLabel: "٩ سنوات · ملف طفل",
      guardianName: "أبو عمر",
      loginHint: "دخول مبسّط: omar09 + PIN (بدون إيميل)",
      level: 7,
      xp: 1240,
      streakDays: 14,
      badges: ["مثابر ١٤ يوم", "حافظ سورة القلم", "بطل التجويد"],
      nextSession: {
        groupName: "حلقة الفجر للحفظ",
        teacher: "أ. سلمى عادل",
        subject: "quran",
        timeLabel: "اليوم · ٤:٣٠ م",
        provider: "Zoom",
        meetingUrl: "https://zoom.us/j/9481203441",
        isLive: true,
      },
      hifzSummary: {
        currentSurah: "سورة الملك",
        sabaq: "الآيات ١–١٠",
        sabaqi: "سورة القلم كاملة",
        manzil: "سورة المزّمّل",
        lastRating: "ممتاز",
        teacherNote: "تلاوة جميلة جداً يا عمر! درّب نفسك على غنة النون في آية ٤.",
      },
      arabicSummary: {
        currentUnit: "الوحدة ٣ · التنوين",
        masteredWords: 38,
        totalWords: 50,
      },
      assignedChallenges: [
        {
          id: "ch_1",
          title: "رتّب آيات بداية سورة الملك",
          template: "sequence",
          subject: "quran",
          xpReward: 60,
          completed: false,
        },
        {
          id: "ch_2",
          title: "وصّل حكم التجويد بالمثال الصحيح",
          template: "match",
          subject: "quran",
          xpReward: 50,
          completed: false,
        },
        {
          id: "ch_3",
          title: "أكمل الآية / اختر التشكيل الصحيح",
          template: "quiz",
          subject: "arabic",
          xpReward: 40,
          completed: false,
        },
      ],
    },
    {
      id: "stu_maryam",
      name: "مريم خالد",
      isChild: false,
      ageLabel: "طالبة بالغة",
      loginHint: "maryam@example.com",
      level: 12,
      xp: 2890,
      streakDays: 30,
      badges: ["التزام ٣٠ يوم", "إتقان الجزء الأول", "متفوقة في النحو"],
      nextSession: {
        groupName: "إتقان التجويد (فردي)",
        teacher: "أ. سلمى عادل",
        subject: "quran",
        timeLabel: "اليوم · ٩:٠٠ م",
        provider: "Google Meet",
        meetingUrl: "https://meet.google.com/etk-taj-109",
      },
      hifzSummary: {
        currentSurah: "سورة البقرة",
        sabaq: "الآيات ١٤٢–١٥٠",
        sabaqi: "الآيات ١٢٠–١٤١",
        manzil: "الجزء الأول كاملاً",
        lastRating: "جيد جداً",
        teacherNote: "مراجعة الإخفاء الشفوي ومخارج الحروف المفخمة.",
      },
      arabicSummary: {
        currentUnit: "العربية القرآنية · الأفعال الثلاثية",
        masteredWords: 112,
        totalWords: 120,
      },
      assignedChallenges: [
        {
          id: "ch_1",
          title: "رتّب آيات بداية سورة الملك",
          template: "sequence",
          subject: "quran",
          xpReward: 60,
          completed: false,
        },
        {
          id: "ch_2",
          title: "وصّل حكم التجويد بالمثال الصحيح",
          template: "match",
          subject: "quran",
          xpReward: 50,
          completed: false,
        },
        {
          id: "ch_3",
          title: "أكمل الآية / اختر التشكيل الصحيح",
          template: "quiz",
          subject: "arabic",
          xpReward: 40,
          completed: false,
        },
      ],
    },
  ],
  activeStudentId: "stu_omar",
  leaderboardOptIn: true,
  lastEvent: null,
};

const listeners = new Set<() => void>();

function emit() {
  listeners.forEach((l) => l());
}

function setState(updater: (prev: EtkanProtoStoreState) => EtkanProtoStoreState) {
  storeState = updater(storeState);
  emit();
}

export function useEtkanProtoStore() {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => storeState,
    () => storeState
  );
}

export function getMemberEffectivePermissions(
  state: EtkanProtoStoreState,
  memberId: string
): Set<PermissionKey> {
  const member = state.members.find((m) => m.id === memberId);
  const perms = new Set<PermissionKey>();
  if (!member) return perms;
  for (const rId of member.roleIds) {
    const role = state.roles.find((r) => r.id === rId);
    role?.permissions.forEach((p) => perms.add(p));
  }
  return perms;
}

export const protoStoreActions = {
  toggleRolePermission(roleId: string, perm: PermissionKey) {
    setState((prev) => ({
      ...prev,
      roles: prev.roles.map((r) => {
        if (r.id !== roleId || r.isLocked) return r;
        const has = r.permissions.includes(perm);
        return {
          ...r,
          permissions: has
            ? r.permissions.filter((p) => p !== perm)
            : [...r.permissions, perm],
        };
      }),
      lastEvent: `تم تحديث صلاحية الدور فوراً — يمكنك رؤية أثرها مباشرة في بوابة المدرس (/teachers).`,
    }));
  },

  createCustomRole(name: string, description: string, permissions: PermissionKey[]) {
    const id = `role_custom_${Date.now()}`;
    setState((prev) => ({
      ...prev,
      roles: [
        ...prev.roles,
        {
          id,
          name: name.trim(),
          code: "Custom Role",
          description: description.trim() || "دور مخصص أنشأه مالك الأكاديمية.",
          isBuiltIn: false,
          permissions,
        },
      ],
      lastEvent: `تم إنشاء الدور المخصص «${name.trim()}» بـ ${permissions.length} صلاحيات.`,
    }));
    return id;
  },

  deleteCustomRole(roleId: string) {
    setState((prev) => {
      const target = prev.roles.find((r) => r.id === roleId);
      if (!target || target.isBuiltIn) return prev;
      return {
        ...prev,
        roles: prev.roles.filter((r) => r.id !== roleId),
        members: prev.members.map((m) => ({
          ...m,
          roleIds: m.roleIds.filter((id) => id !== roleId),
        })),
        lastEvent: `تم حذف الدور المخصص «${target.name}».`,
      };
    });
  },

  toggleMemberRole(memberId: string, roleId: string) {
    setState((prev) => ({
      ...prev,
      members: prev.members.map((m) => {
        if (m.id !== memberId) return m;
        const has = m.roleIds.includes(roleId);
        // Prevent removing last role
        if (has && m.roleIds.length === 1) return m;
        return {
          ...m,
          roleIds: has ? m.roleIds.filter((id) => id !== roleId) : [...m.roleIds, roleId],
        };
      }),
      lastEvent: "تم تحديث أدوار العضو وإعادة حساب صلاحياته الفعلية تلقائياً.",
    }));
  },

  setActiveTeacherPreview(memberId: string) {
    setState((prev) => ({
      ...prev,
      activeTeacherMemberId: memberId,
      lastEvent: null,
    }));
  },

  updateAttendance(
    sessionId: string,
    studentId: string,
    status: "حاضر" | "غائب" | "بعذر"
  ) {
    setState((prev) => ({
      ...prev,
      teacherSessions: prev.teacherSessions.map((s) => {
        if (s.id !== sessionId) return s;
        return {
          ...s,
          attendees: s.attendees.map((a) => {
            if (a.studentId !== studentId) return a;
            const dec =
              a.status !== "حاضر" &&
              status === "حاضر" &&
              typeof a.packLeft === "number" &&
              a.packLeft > 0;
            return {
              ...a,
              status,
              packLeft: dec ? a.packLeft! - 1 : a.packLeft,
            };
          }),
        };
      }),
      lastEvent: `تم تحديث الحضور إلى «${status}».`,
    }));
  },

  saveQuranLog(
    sessionId: string,
    patch: NonNullable<TeacherSessionItem["quranLog"]>
  ) {
    const savedAt = new Date().toLocaleTimeString("ar-EG", {
      hour: "2-digit",
      minute: "2-digit",
    });
    setState((prev) => ({
      ...prev,
      teacherSessions: prev.teacherSessions.map((s) =>
        s.id === sessionId ? { ...s, quranLog: { ...patch, savedAt } } : s
      ),
      // Also reflect directly in Omar's student portal!
      students: prev.students.map((st) =>
        st.id === "stu_omar"
          ? {
              ...st,
              hifzSummary: {
                ...st.hifzSummary,
                sabaq: patch.sabaq,
                sabaqi: patch.sabaqi,
                manzil: patch.manzil,
                lastRating: patch.rating,
                teacherNote: patch.tajweedNote,
              },
            }
          : st
      ),
      lastEvent: `تم حفظ سجل التسميع الثلاثي وتحديث صفحة الطالب فوراً (${savedAt}).`,
    }));
  },

  saveArabicLog(
    sessionId: string,
    patch: NonNullable<TeacherSessionItem["arabicLog"]>
  ) {
    const savedAt = new Date().toLocaleTimeString("ar-EG", {
      hour: "2-digit",
      minute: "2-digit",
    });
    setState((prev) => ({
      ...prev,
      teacherSessions: prev.teacherSessions.map((s) =>
        s.id === sessionId ? { ...s, arabicLog: { ...patch, savedAt } } : s
      ),
      lastEvent: `تم حفظ تقييم المهارات الأربع للعربية (${savedAt}).`,
    }));
  },

  assignGameChallenge(title: string, template: "sequence" | "match" | "quiz", subject: "quran" | "arabic") {
    const id = `ch_${Date.now()}`;
    setState((prev) => ({
      ...prev,
      students: prev.students.map((st) => ({
        ...st,
        assignedChallenges: [
          {
            id,
            title,
            template,
            subject,
            xpReward: 50,
            completed: false,
          },
          ...st.assignedChallenges,
        ],
      })),
      lastEvent: `تم إرسال التحدي «${title}» للطلبة — سيظهر الآن في بوابة الطالب (/student).`,
    }));
  },

  setActiveStudent(studentId: string) {
    setState((prev) => ({ ...prev, activeStudentId: studentId }));
  },

  toggleLeaderboardOptIn() {
    setState((prev) => ({
      ...prev,
      leaderboardOptIn: !prev.leaderboardOptIn,
    }));
  },

  completeChallenge(studentId: string, challengeId: string, bonusXp: number) {
    setState((prev) => ({
      ...prev,
      students: prev.students.map((st) => {
        if (st.id !== studentId) return st;
        const alreadyDone = st.assignedChallenges.find(
          (c) => c.id === challengeId
        )?.completed;
        return {
          ...st,
          xp: alreadyDone ? st.xp : st.xp + bonusXp,
          streakDays: alreadyDone ? st.streakDays : st.streakDays + 1,
          assignedChallenges: st.assignedChallenges.map((c) =>
            c.id === challengeId ? { ...c, completed: true } : c
          ),
        };
      }),
      lastEvent: `أحسنت! تم احتساب +${bonusXp} XP وتحديث سلسلة الالتزام.`,
    }));
  },
};
