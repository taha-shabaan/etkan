// THROWAWAY PROTOTYPE DATA — Arabic-first calm SaaS model matching GLOSSARY.md

export type NavSection =
  | "home"
  | "groups"
  | "students"
  | "teachers"
  | "chat"
  | "library"
  | "tuition"
  | "roles";

export type SubjectKey = "quran" | "arabic";

export interface ProtoGroup {
  id: string;
  name: string;
  subject: SubjectKey;
  type: "فردي" | "مجموعة";
  teacher: string;
  studentsCount: number;
  capacity: number;
  timeLabel: string;
  studentTimeLabel: string;
  provider: "Zoom" | "Google Meet";
  meetingUrl: string;
  isLive?: boolean;
  progressLabel: string; // e.g., سورة الملك ١–١٠ or الوحدة ٣
  ayahSample?: string;
}

export interface ProtoStudent {
  id: string;
  name: string;
  ageLabel: string;
  isChild: boolean;
  guardian?: string;
  subject: SubjectKey;
  teacher: string;
  groupName: string;
  lastProgress: string;
  streakDays: number;
  tuitionStatus: "مدفوع" | "مستحق" | "متأخر";
  packRemaining?: number;
}

export interface ProtoTeacher {
  id: string;
  name: string;
  roleLabel: string;
  subjects: SubjectKey[];
  credential: string;
  studentsCount: number;
  groupsCount: number;
  status: "متاح الآن" | "في حلقة" | "غير متصل";
  meetingConnected: string;
}

export interface ProtoChatThread {
  id: string;
  title: string;
  subtitle: string;
  kind: "مباشر" | "مجموعة" | "ولي أمر";
  unread: number;
  lastMessage: string;
  lastTime: string;
  messages: {
    id: string;
    sender: string;
    fromMe: boolean;
    text: string;
    time: string;
    isVoice?: boolean;
    duration?: string;
  }[];
}

export interface ProtoLibraryItem {
  id: string;
  title: string;
  author: string;
  kind: "كتاب" | "مقال";
  scope: "مكتبة إتقان" | "مكتبة الأكاديمية";
  subject: SubjectKey;
  audience: "الجميع" | "للمدرسين فقط";
  pagesOrTime: string;
}

export interface ProtoTuitionItem {
  id: string;
  student: string;
  payer: string;
  planType: "شهري" | "باقة حصص";
  amount: string;
  status: "مدفوع" | "مستحق" | "متأخر";
  detail: string;
}

export interface EtkanArState {
  academyName: string;
  subdomain: string;
  ownerName: string;
  ownerRole: string;
  todayAyah: { text: string; ref: string };
  groups: ProtoGroup[];
  students: ProtoStudent[];
  teachers: ProtoTeacher[];
  chats: ProtoChatThread[];
  library: ProtoLibraryItem[];
  tuition: ProtoTuitionItem[];
  toastNote: string | null;
}

export const INITIAL_AR_STATE: EtkanArState = {
  academyName: "أكاديمية النور",
  subdomain: "alnoor.etkan.com",
  ownerName: "أحمد منصور",
  ownerRole: "مالك الأكاديمية · مدرس",
  todayAyah: {
    text: "﴿وَرَتِّلِ الْقُرْآنَ تَرْتِيلًا﴾",
    ref: "المزّمّل · آية ٤",
  },
  groups: [
    {
      id: "g1",
      name: "حلقة الفجر للحفظ",
      subject: "quran",
      type: "مجموعة",
      teacher: "أ. أحمد منصور",
      studentsCount: 4,
      capacity: 5,
      timeLabel: "٤:٣٠ م (القاهرة)",
      studentTimeLabel: "٩:٣٠ ص بتوقيت كندا",
      provider: "Zoom",
      meetingUrl: "https://zoom.us/j/9481203441",
      isLive: true,
      progressLabel: "سورة الملك · الآيات ١–١٠",
      ayahSample: "تَبَارَكَ الَّذِي بِيَدِهِ الْمُلْكُ وَهُوَ عَلَىٰ كُلِّ شَيْءٍ قَدِيرٌ",
    },
    {
      id: "g2",
      name: "يوسف طارق — حفظ فردي",
      subject: "quran",
      type: "فردي",
      teacher: "أ. أحمد منصور",
      studentsCount: 1,
      capacity: 1,
      timeLabel: "٦:٠٠ م (القاهرة)",
      studentTimeLabel: "١١:٠٠ ص بتوقيت أمريكا",
      provider: "Google Meet",
      meetingUrl: "https://meet.google.com/etk-qur-an2",
      progressLabel: "سورة النبأ · الآيات ١–٢٠",
      ayahSample: "عَمَّ يَتَسَاءَلُونَ ۝ عَنِ النَّبَإِ الْعَظِيمِ",
    },
    {
      id: "g3",
      name: "تأسيس العربية (نور البيان)",
      subject: "arabic",
      type: "مجموعة",
      teacher: "أ. سلمى عادل",
      studentsCount: 3,
      capacity: 4,
      timeLabel: "٧:٣٠ م (القاهرة)",
      studentTimeLabel: "٥:٣٠ م بتوقيت لندن",
      provider: "Zoom",
      meetingUrl: "https://zoom.us/my/ustadha-salma",
      progressLabel: "الوحدة ٣ · التنوين والسكون",
    },
    {
      id: "g4",
      name: "مريم خالد — إتقان التجويد",
      subject: "quran",
      type: "فردي",
      teacher: "أ. سلمى عادل",
      studentsCount: 1,
      capacity: 1,
      timeLabel: "٩:٠٠ م (القاهرة)",
      studentTimeLabel: "٧:٠٠ م بتوقيت بريطانيا",
      provider: "Google Meet",
      meetingUrl: "https://meet.google.com/etk-taj-109",
      progressLabel: "سورة البقرة · الآيات ١٤٢–١٥٠",
    },
  ],
  students: [
    {
      id: "s1",
      name: "عمر حسن",
      ageLabel: "٩ سنوات",
      isChild: true,
      guardian: "أبو عمر",
      subject: "quran",
      teacher: "أ. أحمد منصور",
      groupName: "حلقة الفجر للحفظ",
      lastProgress: "سورة الملك ١–١٠ · ممتاز",
      streakDays: 14,
      tuitionStatus: "مستحق",
      packRemaining: 1,
    },
    {
      id: "s2",
      name: "يوسف طارق",
      ageLabel: "١١ سنة",
      isChild: true,
      guardian: "أم يوسف",
      subject: "quran",
      teacher: "أ. أحمد منصور",
      groupName: "يوسف طارق — حفظ فردي",
      lastProgress: "سورة النبأ ١–٢٠ · جيد جداً",
      streakDays: 11,
      tuitionStatus: "متأخر",
    },
    {
      id: "s3",
      name: "أمينة فاروق",
      ageLabel: "٨ سنوات",
      isChild: true,
      guardian: "د. فاروق",
      subject: "arabic",
      teacher: "أ. سلمى عادل",
      groupName: "تأسيس العربية (نور البيان)",
      lastProgress: "التنوين · ٨٨٪ قراءة",
      streakDays: 8,
      tuitionStatus: "مدفوع",
    },
    {
      id: "s4",
      name: "مريم خالد",
      ageLabel: "بالغ",
      isChild: false,
      subject: "quran",
      teacher: "أ. سلمى عادل",
      groupName: "مريم خالد — إتقان التجويد",
      lastProgress: "البقرة ١٤٢–١٥٠ · مراجعة",
      streakDays: 30,
      tuitionStatus: "مدفوع",
      packRemaining: 5,
    },
    {
      id: "s5",
      name: "حمزة نبيل",
      ageLabel: "بالغ",
      isChild: false,
      subject: "quran",
      teacher: "أ. أحمد منصور",
      groupName: "حلقة الفجر للحفظ",
      lastProgress: "اللعبة: ترتيب آيات ١٠/١٠",
      streakDays: 21,
      tuitionStatus: "مدفوع",
    },
  ],
  teachers: [
    {
      id: "t1",
      name: "أ. أحمد منصور",
      roleLabel: "مالك الأكاديمية · مدرس",
      subjects: ["quran"],
      credential: "إجازة حفص عن عاصم · الأزهر",
      studentsCount: 16,
      groupsCount: 5,
      status: "في حلقة",
      meetingConnected: "Zoom + Google Meet",
    },
    {
      id: "t2",
      name: "أ. سلمى عادل",
      roleLabel: "مدرسة",
      subjects: ["quran", "arabic"],
      credential: "ليسانس لغة عربية · نور البيان",
      studentsCount: 12,
      groupsCount: 4,
      status: "متاح الآن",
      meetingConnected: "Zoom (يدوي)",
    },
    {
      id: "t3",
      name: "أ. كريم عبد الله",
      roleLabel: "مشرف تجويد",
      subjects: ["quran"],
      credential: "إجازة القراءات العشر الصغرى",
      studentsCount: 7,
      groupsCount: 2,
      status: "غير متصل",
      meetingConnected: "Google Meet",
    },
  ],
  chats: [
    {
      id: "c1",
      title: "حلقة الفجر للحفظ",
      subtitle: "مجموعة · ٤ طلاب + أولياء الأمور",
      kind: "مجموعة",
      unread: 2,
      lastMessage: "تسجيل صوتي لتلاوة عمر (٠:٤٢)",
      lastTime: "منذ ٥ د",
      messages: [
        {
          id: "m1",
          sender: "أبو عمر",
          fromMe: false,
          text: "السلام عليكم شيخ أحمد، ده تسميع عمر لآيات سورة الملك قبل الحلقة.",
          time: "٤:١٠ م",
        },
        {
          id: "m2",
          sender: "أبو عمر",
          fromMe: false,
          text: "تسجيل صوتي · سورة الملك ١–٥",
          time: "٤:١١ م",
          isVoice: true,
          duration: "0:42",
        },
        {
          id: "m3",
          sender: "أنت",
          fromMe: true,
          text: "ما شاء الله يا عمر! ممتاز جداً، ننتبه بس لغنة النون في الآية ٤. موعدنا ٤:٣٠ بإذن الله.",
          time: "٤:١٥ م",
        },
      ],
    },
    {
      id: "c2",
      title: "أم يوسف (ولي أمر)",
      subtitle: "مباشر · متابعة يوسف طارق",
      kind: "ولي أمر",
      unread: 1,
      lastMessage: "ممكن نأجل حلقة الخميس ربع ساعة؟",
      lastTime: "منذ ٢٥ د",
      messages: [
        {
          id: "m4",
          sender: "أم يوسف",
          fromMe: false,
          text: "السلام عليكم، ممكن نأجل حلقة الخميس ربع ساعة عشان ميعاد المدرسة؟",
          time: "٣:٥٠ م",
        },
      ],
    },
    {
      id: "c3",
      title: "مريم خالد",
      subtitle: "مباشر · طالبة",
      kind: "مباشر",
      unread: 0,
      lastMessage: "جزاك الله خيراً، تم تحميل ملف التجويد",
      lastTime: "أمس",
      messages: [
        {
          id: "m5",
          sender: "مريم خالد",
          fromMe: false,
          text: "جزاك الله خيراً، تم تحميل ملف أحكام الميم الساكنة من المكتبة.",
          time: "أمس ٩:٣٠ م",
        },
      ],
    },
  ],
  library: [
    {
      id: "l1",
      title: "تحفة الأطفال والغلمان في تجويد القرآن",
      author: "سليمان الجمزوري",
      kind: "كتاب",
      scope: "مكتبة إتقان",
      subject: "quran",
      audience: "الجميع",
      pagesOrTime: "٢٨ صفحة · PDF",
    },
    {
      id: "l2",
      title: "نور البيان في معلم القراءة بالقرآن",
      author: "طارق السعيد",
      kind: "كتاب",
      scope: "مكتبة الأكاديمية",
      subject: "arabic",
      audience: "الجميع",
      pagesOrTime: "٨٤ صفحة · PDF",
    },
    {
      id: "l3",
      title: "كيف تدير حلقة قرآن أونلاين للأطفال في ٣٠ دقيقة؟",
      author: "فريق إتقان التربوي",
      kind: "مقال",
      scope: "مكتبة إتقان",
      subject: "quran",
      audience: "للمدرسين فقط",
      pagesOrTime: "قراءة ٦ دقائق",
    },
    {
      id: "l4",
      title: "بطاقات المفردات القرآنية — المستوى الأول",
      author: "أ. سلمى عادل",
      kind: "مقال",
      scope: "مكتبة الأكاديمية",
      subject: "arabic",
      audience: "الجميع",
      pagesOrTime: "٥٠ كلمة مرتبطة بالألعاب",
    },
  ],
  tuition: [
    {
      id: "p1",
      student: "عمر حسن",
      payer: "أبو عمر",
      planType: "باقة حصص",
      amount: "٨٠٠ ج.م",
      status: "مستحق",
      detail: "متبقي حصة واحدة من ٨",
    },
    {
      id: "p2",
      student: "يوسف طارق",
      payer: "أم يوسف",
      planType: "شهري",
      amount: "$65",
      status: "متأخر",
      detail: "متأخر ٤ أيام · تحويل بنكي",
    },
    {
      id: "p3",
      student: "أمينة فاروق",
      payer: "د. فاروق",
      planType: "شهري",
      amount: "٦٠٠ ج.م",
      status: "مدفوع",
      detail: "فودافون كاش · ٢٧ ديسمبر",
    },
    {
      id: "p4",
      student: "مريم خالد",
      payer: "طالبة بالغة",
      planType: "باقة حصص",
      amount: "£48",
      status: "مدفوع",
      detail: "متبقي ٥ حصص من ٨",
    },
  ],
  toastNote: null,
};

export interface ArProtoActions {
  markPaid: (id: string) => void;
  sendMessage: (chatId: string, text: string) => void;
  notify: (msg: string) => void;
}
