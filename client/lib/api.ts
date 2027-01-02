import { extractSubdomainFromHost } from "./subdomain";

export interface AcademyView {
  id: string;
  name: string;
  slug: string;
  subdomain: string;
  plan: string;
  status: string;
  default_locale: "ar" | "en";
  direction: "rtl" | "ltr";
  allow_self_registration?: boolean;
}

export interface UserView {
  id: string;
  email?: string;
  username?: string;
  first_name: string;
  last_name: string;
  is_child: boolean;
  status: string;
}

export interface MeResponse {
  user: UserView;
  user_type: "tenant_user" | "child_profile";
  roles: string[];
  permissions: string[];
  academy: AcademyView;
}

export interface PermissionDef {
  code: string;
  group: string;
  label_ar: string;
  label_en: string;
}

export interface RoleView {
  id: string;
  academy_id: string;
  code: string;
  name: string;
  description: string;
  is_built_in: boolean;
  is_locked: boolean;
  permissions: string[];
}

export interface MemberRoleView {
  user_id: string;
  status: string;
  role_ids: string[];
  role_names: string[];
  effective_permissions: string[];
}

export interface InvitationResult {
  id: string;
  code: string;
  join_url: string;
  role_code: string;
  max_uses?: number;
  expires_at: string;
}

export interface InvitationView {
  id: string;
  role_code: string;
  invited_email?: string;
  max_uses: number;
  used_count: number;
  expires_at: string;
  revoked_at?: string;
  created_at: string;
}

export interface TeacherView {
  user_id: string;
  first_name: string;
  last_name: string;
  email: string;
  status: string;
  active_class_group_count: number;
  joined_at: string;
}

export interface ClassGroupView {
  id: string;
  academy_id: string;
  name: string;
  subject_code: string;
  teacher_id: string;
  max_students: number;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface ClassGroupReassignmentView {
  id: string;
  class_group_id: string;
  previous_teacher_id: string;
  new_teacher_id: string;
  reassigned_by: string;
  reason: string;
  reassigned_at: string;
}

export interface DeactivateTeacherResult {
  teacher_id: string;
  status: string;
  active_class_groups: ClassGroupView[];
}

export interface StudentView {
  user_id: string;
  first_name: string;
  last_name: string;
  email?: string;
  username?: string;
  is_child: boolean;
  status: string;
  joined_at: string;
}

export type SessionStatus = "scheduled" | "live" | "completed" | "cancelled";
export type AttendanceStatus = "scheduled" | "present" | "absent" | "excused" | "cancelled";

export interface SessionView {
  id: string;
  academy_id: string;
  class_group_id: string;
  teacher_id: string;
  starts_at: string;
  ends_at: string;
  starts_at_local: string;
  ends_at_local: string;
  timezone: string;
  status: SessionStatus;
  meeting_url?: string;
  meeting_provider?: string;
}

export interface AttendanceView {
  student_id: string;
  status: AttendanceStatus;
  notes?: string;
  marked_by?: string;
  marked_at?: string;
}

export interface SessionDetailView extends SessionView {
  attendance: AttendanceView[];
}

export type MeetingProviderKey = "zoom" | "google_meet";

export interface MeetingConnectionView {
  provider: MeetingProviderKey;
  configured: boolean;
  connected: boolean;
  account_email?: string;
  connected_at?: string;
}

export interface MeetingConnectView {
  provider: MeetingProviderKey;
  auth_url: string;
  redirect_uri: string;
}

export type ConversationKind = "direct" | "class_group" | "announcement";
export type ChatMessageType = "text" | "voice_note" | "image" | "file";

export interface ConversationParticipantView {
  user_id: string;
  role: "member" | "observer";
}

export interface ConversationView {
  id: string;
  academy_id: string;
  kind: ConversationKind;
  title?: string;
  class_group_id?: string;
  created_by: string;
  created_at: string;
  updated_at: string;
  participants?: ConversationParticipantView[];
  read_only: boolean;
}

export interface ChatMessageView {
  id: string;
  conversation_id: string;
  sender_id: string;
  message_type: ChatMessageType;
  body?: string;
  attachment_key?: string;
  attachment_url?: string;
  attachment_content_type?: string;
  attachment_size_bytes?: number;
  duration_seconds?: number;
  created_at: string;
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, message: string, code = "api_error") {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export function detectHostAcademySlug(): string | null {
  if (typeof window === "undefined") return null;
  return extractSubdomainFromHost(window.location.hostname);
}

export function detectAcademySlug(): string | null {
  if (typeof window === "undefined") return null;
  const params = new URLSearchParams(window.location.search);
  const fromQuery = params.get("academy")?.trim().toLowerCase();
  if (fromQuery) return fromQuery;
  return detectHostAcademySlug();
}

let refreshPromise: Promise<boolean> | null = null;

async function tryRefreshSession(slug: string | null): Promise<boolean> {
  if (!refreshPromise) {
    refreshPromise = fetch("/api/v1/academy/identity/auth/refresh", {
      method: "POST",
      credentials: "include",
      headers: slug ? { "X-Academy-Slug": slug } : {},
    })
      .then((res) => res.ok)
      .catch(() => false)
      .finally(() => {
        refreshPromise = null;
      });
  }
  return refreshPromise;
}

const NO_REFRESH_PATHS = new Set([
  "/academy/identity/auth/login",
  "/academy/identity/auth/refresh",
  "/academy/identity/auth/logout",
  "/academy/identity/auth/child-pin",
  "/academy/current",
]);

export async function apiFetch<T>(
  path: string,
  options: RequestInit & { academySlug?: string | null; locale?: "ar" | "en" } = {}
): Promise<T> {
  const { academySlug, locale, headers: rawHeaders, ...rest } = options;
  const slug = academySlug ?? detectAcademySlug();
  const headers = new Headers(rawHeaders);

  if (slug && !headers.has("X-Academy-Slug")) {
    headers.set("X-Academy-Slug", slug);
  }
  if (locale && !headers.has("X-Locale")) {
    headers.set("X-Locale", locale);
  }
  if (rest.body && !(rest.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const doFetch = () =>
    fetch(`/api/v1${path}`, {
      ...rest,
      headers,
      credentials: "include",
    });

  let res = await doFetch();

  if (res.status === 401 && !NO_REFRESH_PATHS.has(path) && !path.startsWith("/academy/identity/join/")) {
    const refreshed = await tryRefreshSession(slug);
    if (refreshed) {
      res = await doFetch();
    }
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  let json: Record<string, unknown> | null = null;
  if (text) {
    try {
      json = JSON.parse(text) as Record<string, unknown>;
    } catch {
      json = null;
    }
  }

  if (!res.ok) {
    const msg =
      (typeof json?.error === "string" && json.error) ||
      (typeof json?.message === "string" && json.message) ||
      `Request failed (${res.status})`;
    throw new ApiError(res.status, msg);
  }

  return (json ?? {}) as T;
}

export interface SurahRange {
  surah: number;
  from_ayah: number;
  to_ayah: number;
}

export interface QuranRecitationPayload {
  track_mode: "memorization" | "noorani_qaida" | "noor_al_bayan";
  new_memorization?: SurahRange;
  recent_review?: SurahRange;
  old_review?: SurahRange;
  reading_lesson?: string;
  tajweed_notes?: string;
}

export interface ArabicVocabItem {
  word: string;
  meaning: string;
  mastered: boolean;
}

export interface ArabicProgressPayload {
  level_name: string;
  unit_name: string;
  lesson_name: string;
  reading_score?: number;
  listening_score?: number;
  speaking_score?: number;
  writing_score?: number;
  vocab_items?: ArabicVocabItem[];
  grammar_rule?: string;
}

export interface SubjectView {
  code: string;
  name_ar: string;
  name_en: string;
  is_active: boolean;
  sort_order: number;
}

export interface ProgressLogView {
  id: string;
  academy_id: string;
  subject_code: string;
  track_id?: string;
  class_group_id?: string;
  session_id?: string;
  assignment_id?: string;
  student_id: string;
  teacher_id: string;
  evaluation_rating?: number;
  notes: string;
  voice_note_ref?: string;
  logged_at: string;
  created_at: string;
  extension?: QuranRecitationPayload | ArabicProgressPayload | Record<string, unknown>;
}

export type MiniGameTemplate = "sequence" | "match" | "quiz";

export interface GamificationChallengeView {
  id: string;
  academy_id: string;
  subject_code: string;
  template: MiniGameTemplate;
  title: string;
  content_payload: Record<string, unknown>;
  xp_reward: number;
  is_practice: boolean;
  assigned_student_id?: string;
  class_group_id?: string;
  created_by: string;
  status: string;
  created_at: string;
}

export interface GamificationProfileView {
  academy_id: string;
  student_id: string;
  total_xp: number;
  level: number;
  current_streak: number;
  longest_streak: number;
  leaderboard_opt_in: boolean;
  display_mode: "real_name" | "pseudonym";
  pseudonym: string;
  badges: Array<{ code: string; earned_at: string }>;
}

export interface LeaderboardEntryView {
  student_id: string;
  display_name: string;
  display_mode: "real_name" | "pseudonym";
  total_xp: number;
  level: number;
  current_streak: number;
  rank: number;
}

export interface LibraryItemView {
  id: string;
  academy_id?: string;
  scope: "platform" | "academy";
  subject_code: string;
  content_type: "book_pdf" | "article";
  audience: "all_members" | "teachers_only";
  title: string;
  description: string;
  article_body?: string;
  file_url?: string;
  file_size_bytes?: number;
  created_at: string;
  updated_at: string;
}

export interface LibraryStorageUsageView {
  used_bytes: number;
  quota_bytes: number;
}

export const api = {
  getCurrentAcademy: (slug?: string | null, locale?: "ar" | "en") =>
    apiFetch<{ academy: AcademyView; request_locale: "ar" | "en"; direction: "rtl" | "ltr" }>(
      "/academy/current",
      { academySlug: slug, locale }
    ),

  registerAcademy: (input: { name: string; slug: string; default_locale: "ar" | "en" }) =>
    apiFetch<AcademyView>("/academies", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  signupAcademyOwner: (input: {
    academy_name: string;
    academy_slug: string;
    default_locale: "ar" | "en";
    first_name: string;
    last_name: string;
    email: string;
    password: string;
  }) =>
    apiFetch<{ academy: AcademyView; user: UserView }>("/academies/signup", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  updateRegistrationSettings: (allowSelfRegistration: boolean, slug?: string | null) =>
    apiFetch<AcademyView>("/academy/settings/registration", {
      method: "PATCH",
      body: JSON.stringify({ allow_self_registration: allowSelfRegistration }),
      academySlug: slug,
    }),

  selfRegister: (
    input: {
      role_code: "student" | "guardian";
      email: string;
      password: string;
      first_name: string;
      last_name: string;
    },
    slug?: string | null
  ) =>
    apiFetch<{ access_token: string; user: UserView }>("/academy/identity/register", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  listInvitations: (slug?: string | null) =>
    apiFetch<{ invitations: InvitationView[] }>("/academy/identity/invitations", {
      academySlug: slug,
    }),

  revokeInvitation: (invitationId: string, slug?: string | null) =>
    apiFetch<{ status: string }>(
      `/academy/identity/invitations/${encodeURIComponent(invitationId)}/revoke`,
      { method: "POST", academySlug: slug }
    ),

  enrollStudentInClassGroup: (groupId: string, studentId: string, slug?: string | null) =>
    apiFetch<{ status: string }>(
      `/academy/class-groups/${encodeURIComponent(groupId)}/students`,
      {
        method: "POST",
        body: JSON.stringify({ student_id: studentId }),
        academySlug: slug,
      }
    ),

  getMe: (slug?: string | null) =>
    apiFetch<MeResponse>("/academy/identity/me", { academySlug: slug }),

  loginAdult: (input: { email: string; password: string }, slug?: string | null) =>
    apiFetch<{ access_token: string; user: UserView }>("/academy/identity/auth/login", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  logout: (slug?: string | null) =>
    apiFetch<{ status: string }>("/academy/identity/auth/logout", {
      method: "POST",
      academySlug: slug,
    }),

  joinByInvitation: (
    code: string,
    input: { email: string; password: string; first_name?: string; last_name?: string },
    slug?: string | null
  ) =>
    apiFetch<{ access_token: string; user: UserView }>(
      `/academy/identity/join/${encodeURIComponent(code)}`,
      {
        method: "POST",
        body: JSON.stringify(input),
        academySlug: slug,
      }
    ),

  signInChildWithPIN: (input: { username: string; pin: string }, slug?: string | null) =>
    apiFetch<{ access_token: string; user: UserView }>("/academy/identity/auth/child-pin", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  createInvitation: (
    input: { role_code: string; invited_email?: string; max_uses?: number; expires_in_hours?: number },
    slug?: string | null
  ) =>
    apiFetch<InvitationResult>("/academy/identity/invitations", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  listGuardianChildren: (slug?: string | null) =>
    apiFetch<{ children: UserView[] }>("/academy/identity/guardian/children", {
      academySlug: slug,
    }),

  createChildProfile: (
    input: {
      guardian_user_id?: string;
      first_name: string;
      last_name: string;
      username: string;
      pin: string;
      relationship?: string;
    },
    slug?: string | null
  ) =>
    apiFetch<UserView>("/academy/identity/children", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  switchToChildProfile: (childId: string, slug?: string | null) =>
    apiFetch<{ access_token: string; user: UserView }>(
      `/academy/identity/guardian/switch-child/${encodeURIComponent(childId)}`,
      { method: "POST", academySlug: slug }
    ),

  listRoles: (slug?: string | null) =>
    apiFetch<{ roles: RoleView[]; catalog: PermissionDef[] }>("/academy/rbac/roles", {
      academySlug: slug,
    }),

  createCustomRole: (
    input: { name: string; description: string; permissions: string[] },
    slug?: string | null
  ) =>
    apiFetch<RoleView>("/academy/rbac/roles", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  updateRole: (
    roleId: string,
    input: { name: string; description: string; permissions: string[] },
    slug?: string | null
  ) =>
    apiFetch<RoleView>(`/academy/rbac/roles/${encodeURIComponent(roleId)}`, {
      method: "PATCH",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  deleteCustomRole: (roleId: string, slug?: string | null) =>
    apiFetch<void>(`/academy/rbac/roles/${encodeURIComponent(roleId)}`, {
      method: "DELETE",
      academySlug: slug,
    }),

  listMembers: (slug?: string | null) =>
    apiFetch<{ members: MemberRoleView[] }>("/academy/rbac/members", {
      academySlug: slug,
    }),

  setMemberRoles: (userId: string, roleIds: string[], slug?: string | null) =>
    apiFetch<{ status: string }>(
      `/academy/rbac/members/${encodeURIComponent(userId)}/roles`,
      {
        method: "PUT",
        body: JSON.stringify({ role_ids: roleIds }),
        academySlug: slug,
      }
    ),

  listTeachers: (slug?: string | null) =>
    apiFetch<{ teachers: TeacherView[] }>("/academy/teachers", {
      academySlug: slug,
    }),

  deactivateTeacher: (teacherId: string, slug?: string | null) =>
    apiFetch<DeactivateTeacherResult>(
      `/academy/teachers/${encodeURIComponent(teacherId)}/deactivate`,
      { method: "POST", academySlug: slug }
    ),

  listClassGroups: (slug?: string | null, teacherId?: string) => {
    const qs = teacherId ? `?teacher_id=${encodeURIComponent(teacherId)}` : "";
    return apiFetch<{ class_groups: ClassGroupView[] }>(`/academy/class-groups${qs}`, {
      academySlug: slug,
    });
  },

  createClassGroup: (
    input: { name: string; subject_code?: string; teacher_id: string; max_students: number },
    slug?: string | null
  ) =>
    apiFetch<ClassGroupView>("/academy/class-groups", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  reassignClassGroup: (
    groupId: string,
    input: { new_teacher_id: string; reason?: string },
    slug?: string | null
  ) =>
    apiFetch<{ class_group: ClassGroupView; reassignment: ClassGroupReassignmentView }>(
      `/academy/class-groups/${encodeURIComponent(groupId)}/reassign`,
      {
        method: "POST",
        body: JSON.stringify(input),
        academySlug: slug,
      }
    ),

  listClassGroupReassignments: (groupId: string, slug?: string | null) =>
    apiFetch<{ reassignments: ClassGroupReassignmentView[] }>(
      `/academy/class-groups/${encodeURIComponent(groupId)}/reassignments`,
      { academySlug: slug }
    ),

  listStudents: (slug?: string | null) =>
    apiFetch<{ students: StudentView[] }>("/academy/students", {
      academySlug: slug,
    }),

  listSessions: (slug?: string | null) =>
    apiFetch<{ sessions: SessionView[] }>("/academy/teaching/sessions", {
      academySlug: slug,
    }),

  getSession: (sessionId: string, slug?: string | null) =>
    apiFetch<SessionDetailView>(
      `/academy/teaching/sessions/${encodeURIComponent(sessionId)}`,
      { academySlug: slug }
    ),

  scheduleSession: (
    input: {
      class_group_id: string;
      starts_at: string;
      ends_at: string;
      meeting_url?: string;
      meeting_provider?: "auto" | "manual" | "zoom" | "google_meet";
      idempotency_key?: string;
    },
    slug?: string | null
  ) =>
    apiFetch<SessionDetailView>("/academy/teaching/sessions", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  startSession: (sessionId: string, slug?: string | null) =>
    apiFetch<SessionView>(
      `/academy/teaching/sessions/${encodeURIComponent(sessionId)}/start`,
      { method: "POST", academySlug: slug }
    ),

  completeSession: (sessionId: string, slug?: string | null) =>
    apiFetch<SessionView>(
      `/academy/teaching/sessions/${encodeURIComponent(sessionId)}/complete`,
      { method: "POST", academySlug: slug }
    ),

  cancelSession: (sessionId: string, slug?: string | null) =>
    apiFetch<SessionView>(
      `/academy/teaching/sessions/${encodeURIComponent(sessionId)}/cancel`,
      { method: "POST", academySlug: slug }
    ),

  markAttendance: (
    sessionId: string,
    studentId: string,
    input: { status: "scheduled" | "present" | "absent" | "excused"; notes?: string },
    slug?: string | null
  ) =>
    apiFetch<SessionDetailView>(
      `/academy/teaching/sessions/${encodeURIComponent(sessionId)}/attendance/${encodeURIComponent(studentId)}`,
      {
        method: "PUT",
        body: JSON.stringify(input),
        academySlug: slug,
      }
    ),

  updateTimezone: (timezone: string, slug?: string | null) =>
    apiFetch<{ timezone: string }>("/academy/teaching/timezone", {
      method: "PATCH",
      body: JSON.stringify({ timezone }),
      academySlug: slug,
    }),

  listMeetingConnections: (slug?: string | null) =>
    apiFetch<{ connections: MeetingConnectionView[] }>(
      "/academy/teaching/integrations/meetings",
      { academySlug: slug }
    ),

  connectMeetingProvider: (provider: MeetingProviderKey, slug?: string | null) =>
    apiFetch<MeetingConnectView>(
      `/academy/teaching/integrations/meetings/${encodeURIComponent(provider)}/connect`,
      { method: "POST", academySlug: slug }
    ),

  disconnectMeetingProvider: (provider: MeetingProviderKey, slug?: string | null) =>
    apiFetch<void>(
      `/academy/teaching/integrations/meetings/${encodeURIComponent(provider)}`,
      { method: "DELETE", academySlug: slug }
    ),

  listConversations: (slug?: string | null, scope?: "all") => {
    const qs = scope === "all" ? "?scope=all" : "";
    return apiFetch<{ conversations: ConversationView[] }>(
      `/academy/communication/conversations${qs}`,
      { academySlug: slug }
    );
  },

  getChatWSTicket: (slug?: string | null) =>
    apiFetch<{ ticket: string; expires_in: number }>(
      "/academy/communication/ws-ticket",
      { academySlug: slug }
    ),

  createDirectConversation: (recipientUserId: string, slug?: string | null) =>
    apiFetch<ConversationView>("/academy/communication/conversations/direct", {
      method: "POST",
      body: JSON.stringify({ recipient_user_id: recipientUserId }),
      academySlug: slug,
    }),

  createAnnouncement: (title: string, slug?: string | null) =>
    apiFetch<ConversationView>("/academy/communication/conversations/announcements", {
      method: "POST",
      body: JSON.stringify({ title }),
      academySlug: slug,
    }),

  listMessages: (conversationId: string, slug?: string | null) =>
    apiFetch<{ messages: ChatMessageView[] }>(
      `/academy/communication/conversations/${encodeURIComponent(conversationId)}/messages`,
      { academySlug: slug }
    ),

  sendTextMessage: (conversationId: string, body: string, slug?: string | null) =>
    apiFetch<ChatMessageView>(
      `/academy/communication/conversations/${encodeURIComponent(conversationId)}/messages`,
      {
        method: "POST",
        body: JSON.stringify({ body }),
        academySlug: slug,
      }
    ),

  uploadChatAttachment: (
    conversationId: string,
    input: {
      file: File;
      messageType: "voice_note" | "image" | "file";
      body?: string;
      durationSeconds?: number;
    },
    slug?: string | null
  ) => {
    const form = new FormData();
    form.append("file", input.file);
    form.append("message_type", input.messageType);
    if (input.body) form.append("body", input.body);
    if (typeof input.durationSeconds === "number") {
      form.append("duration_seconds", String(input.durationSeconds));
    }
    return apiFetch<ChatMessageView>(
      `/academy/communication/conversations/${encodeURIComponent(conversationId)}/attachments`,
      {
        method: "POST",
        body: form,
        academySlug: slug,
      }
    );
  },

  listSubjects: (slug?: string | null) =>
    apiFetch<{ subjects: SubjectView[] }>("/academy/curriculum/subjects", {
      academySlug: slug,
    }),

  logCurriculumProgress: (
    input: {
      subject_code: string;
      student_id: string;
      class_group_id?: string;
      session_id?: string;
      evaluation_rating?: number;
      notes?: string;
      voice_note_ref?: string;
      extension: QuranRecitationPayload | ArabicProgressPayload | Record<string, unknown>;
    },
    slug?: string | null
  ) =>
    apiFetch<ProgressLogView>("/academy/curriculum/progress-logs", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  listCurriculumProgress: (
    params: { student_id?: string; subject_code?: string; limit?: number } = {},
    slug?: string | null
  ) => {
    const qs = new URLSearchParams();
    if (params.student_id) qs.set("student_id", params.student_id);
    if (params.subject_code) qs.set("subject_code", params.subject_code);
    if (params.limit) qs.set("limit", String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return apiFetch<{ progress_logs: ProgressLogView[] }>(
      `/academy/curriculum/progress-logs${suffix}`,
      { academySlug: slug }
    );
  },

  listGamificationChallenges: (subjectCode?: string, slug?: string | null) => {
    const qs = subjectCode ? `?subject_code=${encodeURIComponent(subjectCode)}` : "";
    return apiFetch<{ challenges: GamificationChallengeView[] }>(
      `/academy/gamification/challenges${qs}`,
      { academySlug: slug }
    );
  },

  createGamificationChallenge: (
    input: {
      subject_code: string;
      template: MiniGameTemplate;
      title: string;
      content_payload: Record<string, unknown>;
      xp_reward?: number;
      is_practice?: boolean;
      assigned_student_id?: string;
    },
    slug?: string | null
  ) =>
    apiFetch<GamificationChallengeView>("/academy/gamification/challenges", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  completeGamificationChallenge: (
    challengeId: string,
    scorePercent: number,
    slug?: string | null
  ) =>
    apiFetch<{ already_awarded: boolean; xp_awarded: number; profile: GamificationProfileView }>(
      `/academy/gamification/challenges/${encodeURIComponent(challengeId)}/complete`,
      {
        method: "POST",
        body: JSON.stringify({ score_percent: scorePercent }),
        academySlug: slug,
      }
    ),

  getGamificationProfile: (studentId?: string, slug?: string | null) => {
    const qs = studentId ? `?student_id=${encodeURIComponent(studentId)}` : "";
    return apiFetch<GamificationProfileView>(`/academy/gamification/profile${qs}`, {
      academySlug: slug,
    });
  },

  updateGamificationPrivacy: (
    input: {
      student_id?: string;
      leaderboard_opt_in: boolean;
      display_mode: "real_name" | "pseudonym";
      pseudonym?: string;
    },
    slug?: string | null
  ) =>
    apiFetch<GamificationProfileView>("/academy/gamification/profile/privacy", {
      method: "PATCH",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  getGamificationLeaderboard: (slug?: string | null) =>
    apiFetch<{ leaderboard: LeaderboardEntryView[] }>("/academy/gamification/leaderboard", {
      academySlug: slug,
    }),

  listLibraryItems: (
    params: { scope?: string; subject_code?: string; content_type?: string } = {},
    slug?: string | null
  ) => {
    const qs = new URLSearchParams();
    if (params.scope) qs.set("scope", params.scope);
    if (params.subject_code) qs.set("subject_code", params.subject_code);
    if (params.content_type) qs.set("content_type", params.content_type);
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return apiFetch<{ items: LibraryItemView[] }>(`/academy/library/items${suffix}`, {
      academySlug: slug,
    });
  },

  publishLibraryArticle: (
    input: {
      subject_code: string;
      audience: "all_members" | "teachers_only";
      title: string;
      description?: string;
      article_body: string;
    },
    slug?: string | null
  ) =>
    apiFetch<LibraryItemView>("/academy/library/articles", {
      method: "POST",
      body: JSON.stringify(input),
      academySlug: slug,
    }),

  uploadLibraryBookPDF: (
    input: {
      subject_code: string;
      audience: "all_members" | "teachers_only";
      title: string;
      description?: string;
      file: File;
    },
    slug?: string | null
  ) => {
    const form = new FormData();
    form.append("subject_code", input.subject_code);
    form.append("audience", input.audience);
    form.append("title", input.title);
    if (input.description) form.append("description", input.description);
    form.append("file", input.file);
    return apiFetch<LibraryItemView>("/academy/library/books", {
      method: "POST",
      body: form,
      academySlug: slug,
    });
  },

  getLibraryStorageUsage: (slug?: string | null) =>
    apiFetch<LibraryStorageUsageView>("/academy/library/storage-usage", {
      academySlug: slug,
    }),
};
