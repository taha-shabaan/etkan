export const queryKeys = {
  academyCurrent: (slug: string | null) => ["academy", "current", slug ?? "default"] as const,
  me: (slug: string | null) => ["identity", "me", slug ?? "default"] as const,
  rbacRoles: (slug: string | null) => ["rbac", "roles", slug ?? "default"] as const,
  rbacMembers: (slug: string | null) => ["rbac", "members", slug ?? "default"] as const,
  teachers: (slug: string | null) => ["roster", "teachers", slug ?? "default"] as const,
  classGroups: (slug: string | null, teacherId?: string) =>
    ["roster", "classGroups", slug ?? "default", teacherId ?? "all"] as const,
  reassignments: (slug: string | null, groupId: string) =>
    ["roster", "reassignments", slug ?? "default", groupId] as const,
  students: (slug: string | null) => ["roster", "students", slug ?? "default"] as const,
  guardianChildren: (slug: string | null) =>
    ["identity", "guardian", "children", slug ?? "default"] as const,
  invitations: (slug: string | null) =>
    ["identity", "invitations", slug ?? "default"] as const,
  sessions: (slug: string | null) => ["teaching", "sessions", slug ?? "default"] as const,
  sessionDetail: (slug: string | null, sessionId: string) =>
    ["teaching", "session", slug ?? "default", sessionId] as const,
  meetingConnections: (slug: string | null) =>
    ["teaching", "meetingConnections", slug ?? "default"] as const,
  conversations: (slug: string | null, scope: "own" | "all") =>
    ["communication", "conversations", slug ?? "default", scope] as const,
  chatMessages: (slug: string | null, conversationId: string) =>
    ["communication", "messages", slug ?? "default", conversationId] as const,
  subjects: (slug: string | null) =>
    ["curriculum", "subjects", slug ?? "default"] as const,
  progressLogsPrefix: ["curriculum", "progressLogs"] as const,
  progressLogs: (slug: string | null, studentId?: string, subjectCode?: string) =>
    ["curriculum", "progressLogs", slug ?? "default", studentId ?? "all", subjectCode ?? "all"] as const,
  gamificationChallenges: (slug: string | null) =>
    ["gamification", "challenges", slug ?? "default"] as const,
  gamificationProfile: (slug: string | null, studentId?: string) =>
    ["gamification", "profile", slug ?? "default", studentId ?? "me"] as const,
  gamificationLeaderboard: (slug: string | null) =>
    ["gamification", "leaderboard", slug ?? "default"] as const,
  libraryItems: (slug: string | null, scope?: string, subject?: string, contentType?: string) =>
    ["library", "items", slug ?? "default", scope ?? "all", subject ?? "all", contentType ?? "all"] as const,
  libraryStorage: (slug: string | null) =>
    ["library", "storage", slug ?? "default"] as const,
};
