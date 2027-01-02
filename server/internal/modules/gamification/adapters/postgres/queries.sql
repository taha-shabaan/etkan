-- name: CreateChallenge :exec
INSERT INTO gamification_challenges (
  id, org_id, subject_code, template, title, content_payload,
  xp_reward, is_practice, assigned_student_id, class_group_id, created_by, status, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- name: GetChallengeByID :one
SELECT id, org_id, subject_code, template, title, content_payload,
       xp_reward, is_practice, assigned_student_id, class_group_id, created_by, status, created_at
FROM gamification_challenges
WHERE org_id = $1 AND id = $2;

-- name: ListChallenges :many
SELECT id, org_id, subject_code, template, title, content_payload,
       xp_reward, is_practice, assigned_student_id, class_group_id, created_by, status, created_at
FROM gamification_challenges
WHERE org_id = $1
  AND status = 'active'
  AND (sqlc.arg(subject_code)::text = '' OR subject_code = sqlc.arg(subject_code)::text)
  AND (
    cardinality(sqlc.arg(student_ids)::uuid[]) = 0
    OR is_practice = true
    OR assigned_student_id = ANY(sqlc.arg(student_ids)::uuid[])
  )
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: UpsertProfile :exec
INSERT INTO gamification_profiles (org_id, student_id, pseudonym, updated_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (org_id, student_id) DO NOTHING;

-- name: LockProfile :one
SELECT org_id, student_id, total_xp, level, current_streak, longest_streak,
       last_activity_date, leaderboard_opt_in, display_mode, pseudonym, updated_at
FROM gamification_profiles
WHERE org_id = $1 AND student_id = $2
FOR UPDATE;

-- name: UpdateProfileStats :exec
UPDATE gamification_profiles
SET total_xp = $3,
    level = $4,
    current_streak = $5,
    longest_streak = $6,
    last_activity_date = $7,
    updated_at = $8
WHERE org_id = $1 AND student_id = $2;

-- name: UpdateProfilePrivacy :one
UPDATE gamification_profiles
SET leaderboard_opt_in = $3,
    display_mode = $4,
    pseudonym = $5,
    updated_at = $6
WHERE org_id = $1 AND student_id = $2
RETURNING org_id, student_id, total_xp, level, current_streak, longest_streak,
          last_activity_date, leaderboard_opt_in, display_mode, pseudonym, updated_at;

-- name: InsertCompletionIfNew :execrows
INSERT INTO gamification_completions (
  id, org_id, challenge_id, student_id, source_type, source_key, score_percent, xp_awarded, completed_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (org_id, student_id, source_key) DO NOTHING;

-- name: CountChallengeCompletions :one
SELECT count(*)::int
FROM gamification_completions
WHERE org_id = $1 AND student_id = $2 AND source_type = 'challenge';

-- name: AwardBadge :exec
INSERT INTO gamification_badges (org_id, student_id, badge_code, earned_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (org_id, student_id, badge_code) DO NOTHING;

-- name: ListBadges :many
SELECT badge_code, earned_at
FROM gamification_badges
WHERE org_id = $1 AND student_id = $2
ORDER BY earned_at ASC, badge_code ASC;

-- name: ListLeaderboardProfiles :many
SELECT org_id, student_id, total_xp, level, current_streak, longest_streak,
       last_activity_date, leaderboard_opt_in, display_mode, pseudonym, updated_at
FROM gamification_profiles
WHERE org_id = $1 AND leaderboard_opt_in = true
ORDER BY total_xp DESC, current_streak DESC, student_id ASC
LIMIT $2;
