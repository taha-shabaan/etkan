package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	gamapp "github.com/etkan/server/internal/modules/gamification/app"
	gamdomain "github.com/etkan/server/internal/modules/gamification/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestGamificationTemplatesIdempotentXPStreakAndPrivacy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	clk := testkit.NewFakeClock(time.Date(2027, 5, 1, 10, 0, 0, 0, time.UTC))

	a, err := etkanapp.New(
		etkanapp.Options{BaseDomain: "etkan.com", CORSOrigins: []string{"*"}},
		etkanapp.ExternalPorts{
			DB:      pool,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: testkit.NewStorageSpy(),
		},
	)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(a.Close)
	srv := httptest.NewServer(a.Router)
	t.Cleanup(srv.Close)
	client := srv.Client()

	doReq := func(host, method, path, token, body string) *http.Response {
		t.Helper()
		req, reqErr := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if reqErr != nil {
			t.Fatalf("new request: %v", reqErr)
		}
		req.Host = host
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, doErr := client.Do(req)
		if doErr != nil {
			t.Fatalf("%s %s: %v", method, path, doErr)
		}
		return resp
	}

	regAc := func(name, slug string) (uuid.UUID, string) {
		r := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"`+name+`","slug":"`+slug+`"}`)
		defer r.Body.Close()
		var ac academycontracts.AcademyView
		if err := json.NewDecoder(r.Body).Decode(&ac); err != nil {
			t.Fatalf("decode academy: %v", err)
		}
		return uuid.MustParse(ac.ID), slug + ".etkan.com"
	}
	acAID, hostA := regAc("Gamify Academy A", "gam-a")
	acBID, _ := regAc("Gamify Academy B", "gam-b")

	seedMember := func(orgID uuid.UUID, email, role, first, last string, primaryGuardianID *uuid.UUID) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if primaryGuardianID != nil {
			uname := "child_" + uid.String()[:8]
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, is_child, child_org_id, username, pin_hash, primary_guardian_id, first_name, last_name, status) VALUES ($1,true,$2,$3,'h',$4,$5,$6,'active')`, uid, orgID, uname, *primaryGuardianID, first, last); err != nil {
				t.Fatalf("insert child: %v", err)
			}
		} else {
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h',$3,$4,'active')`, uid, email, first, last); err != nil {
				t.Fatalf("insert user: %v", err)
			}
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, orgID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := a.Academy.AssignRoleByCode(t.Context(), orgID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		userType := "tenant_user"
		if primaryGuardianID != nil {
			userType = "child_profile"
		}
		tok, err := a.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: orgID, UserType: userType})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, teacherTok := seedMember(acAID, "t@gam-a.etkan.com", "teacher", "أحمد", "المعلم", nil)
	guardianID, guardianTok := seedMember(acAID, "g@gam-a.etkan.com", "guardian", "أبو", "يوسف", nil)
	childID, childTok := seedMember(acAID, "", "student", "يوسف", "علي", &guardianID)
	_, otherStudentTok := seedMember(acAID, "s2@gam-a.etkan.com", "student", "سارة", "حسن", nil)
	if _, err := pool.Exec(t.Context(), `INSERT INTO identity_guardian_children (org_id, guardian_user_id, child_user_id, relationship) VALUES ($1,$2,$3,'parent')`, acAID, guardianID, childID); err != nil {
		t.Fatalf("link guardian: %v", err)
	}

	// 1. Student cannot create challenges (403).
	denyCreate := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges", childTok, `{"subject_code":"quran","template":"quiz","title":"x","content_payload":{"questions":[{"prompt":"p","options":["a","b"],"answer_index":0}]}}`)
	denyCreate.Body.Close()
	if denyCreate.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student create challenge -> 403, got %d", denyCreate.StatusCode)
	}

	// 2. Teacher creates challenges across ALL 3 reusable templates for Quran & Arabic.
	create := func(body string) gamdomain.Challenge {
		r := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges", teacherTok, body)
		var ch gamdomain.Challenge
		if err := json.NewDecoder(r.Body).Decode(&ch); err != nil {
			t.Fatalf("decode challenge: %v", err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("expected 201 challenge, got %d", r.StatusCode)
		}
		return ch
	}

	quranSeq := create(`{"subject_code":"quran","template":"sequence","title":"ترتيب سورة الملك","xp_reward":60,"assigned_student_id":"` + childID.String() + `","content_payload":{"items":["تبارك الذي بيده الملك","وهو على كل شيء قدير"]}}`)
	arabicMatch := create(`{"subject_code":"arabic","template":"match","title":"مطابقة المفردات","xp_reward":50,"is_practice":true,"content_payload":{"pairs":[{"id":"p1","left":"كتاب","right":"book"},{"id":"p2","left":"قلم","right":"pen"}]}}`)
	_ = create(`{"subject_code":"arabic","template":"quiz","title":"جمع كتاب","xp_reward":40,"is_practice":true,"content_payload":{"questions":[{"prompt":"ما جمع كتاب؟","options":["كتب","كاتب"],"answer_index":0}]}}`)

	// 3. Unassigned student cannot complete Child's private homework (403).
	s2Deny := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges/"+quranSeq.ID.String()+"/complete", otherStudentTok, `{"score_percent":100}`)
	s2Deny.Body.Close()
	if s2Deny.StatusCode != http.StatusForbidden {
		t.Fatalf("expected other student completing private homework -> 403, got %d", s2Deny.StatusCode)
	}

	// 4. Child completes Quran homework (60 XP, streak=1, badge=first_challenge).
	comp1 := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges/"+quranSeq.ID.String()+"/complete", childTok, `{"score_percent":100}`)
	var res1 gamapp.CompletionResult
	if err := json.NewDecoder(comp1.Body).Decode(&res1); err != nil {
		t.Fatalf("decode comp1: %v", err)
	}
	comp1.Body.Close()
	if comp1.StatusCode != http.StatusOK || res1.AlreadyAwarded || res1.XPAwarded != 60 || res1.Profile.TotalXP != 60 || res1.Profile.CurrentStreak != 1 {
		t.Fatalf("unexpected comp1: status=%d %+v", comp1.StatusCode, res1)
	}

	// 5. Replaying same homework is IDEMPOTENT (already_awarded=true, xp_awarded=0, total_xp still 60).
	compReplay := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges/"+quranSeq.ID.String()+"/complete", childTok, `{"score_percent":100}`)
	var resReplay gamapp.CompletionResult
	if err := json.NewDecoder(compReplay.Body).Decode(&resReplay); err != nil {
		t.Fatalf("decode replay: %v", err)
	}
	compReplay.Body.Close()
	if !resReplay.AlreadyAwarded || resReplay.XPAwarded != 0 || resReplay.Profile.TotalXP != 60 {
		t.Fatalf("expected idempotent replay with 0 XP, got %+v", resReplay)
	}

	// 6. Advance FakeClock +1 day -> completing Arabic practice increments streak=2 & total_xp=110 (level 2, unlocks xp_100!).
	clk.Advance(24 * time.Hour)
	comp2 := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges/"+arabicMatch.ID.String()+"/complete", childTok, `{"score_percent":90}`)
	var res2 gamapp.CompletionResult
	if err := json.NewDecoder(comp2.Body).Decode(&res2); err != nil {
		t.Fatalf("decode comp2: %v", err)
	}
	comp2.Body.Close()
	if res2.Profile.TotalXP != 110 || res2.Profile.Level != 2 || res2.Profile.CurrentStreak != 2 || len(res2.Profile.Badges) < 2 {
		t.Fatalf("expected 110 XP / level 2 / streak 2 / >=2 badges, got %+v", res2.Profile)
	}

	// 7. Session attendance awards 25 XP idempotently once per session.
	sessionID := uuid.New()
	att1 := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/attendance/"+sessionID.String()+"/award", teacherTok, `{"student_id":"`+childID.String()+`"}`)
	att1.Body.Close()
	att2 := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/attendance/"+sessionID.String()+"/award", teacherTok, `{"student_id":"`+childID.String()+`"}`)
	var attRes2 gamapp.CompletionResult
	if err := json.NewDecoder(att2.Body).Decode(&attRes2); err != nil {
		t.Fatalf("decode att2: %v", err)
	}
	att2.Body.Close()
	if !attRes2.AlreadyAwarded || attRes2.Profile.TotalXP != 135 {
		t.Fatalf("expected idempotent session attendance XP=135, got %+v", attRes2)
	}

	// 8. Guardian toggles Child's Leaderboard privacy: pseudonym masks real name; real_name reveals it.
	privResp := doReq(hostA, http.MethodPatch, "/api/v1/academy/gamification/profile/privacy", guardianTok, `{"student_id":"`+childID.String()+`","leaderboard_opt_in":true,"display_mode":"pseudonym","pseudonym":"فارس القرآن"}`)
	privResp.Body.Close()
	if privResp.StatusCode != http.StatusOK {
		t.Fatalf("guardian update privacy: got %d", privResp.StatusCode)
	}
	lb1 := doReq(hostA, http.MethodGet, "/api/v1/academy/gamification/leaderboard", childTok, "")
	var lbBody1 struct {
		Leaderboard []gamdomain.LeaderboardEntry `json:"leaderboard"`
	}
	if err := json.NewDecoder(lb1.Body).Decode(&lbBody1); err != nil {
		t.Fatalf("decode lb1: %v", err)
	}
	lb1.Body.Close()
	if len(lbBody1.Leaderboard) != 1 || lbBody1.Leaderboard[0].DisplayName != "فارس القرآن" {
		t.Fatalf("expected pseudonym masking real name, got %+v", lbBody1.Leaderboard)
	}

	privReal := doReq(hostA, http.MethodPatch, "/api/v1/academy/gamification/profile/privacy", childTok, `{"leaderboard_opt_in":true,"display_mode":"real_name"}`)
	privReal.Body.Close()
	lb2 := doReq(hostA, http.MethodGet, "/api/v1/academy/gamification/leaderboard", childTok, "")
	var lbBody2 struct {
		Leaderboard []gamdomain.LeaderboardEntry `json:"leaderboard"`
	}
	if err := json.NewDecoder(lb2.Body).Decode(&lbBody2); err != nil {
		t.Fatalf("decode lb2: %v", err)
	}
	lb2.Body.Close()
	if len(lbBody2.Leaderboard) != 1 || lbBody2.Leaderboard[0].DisplayName != "يوسف علي" {
		t.Fatalf("expected real name when opted in, got %+v", lbBody2.Leaderboard)
	}

	// 9. Cross-Academy RLS isolation under SET LOCAL ROLE etkan_app.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin rls tx: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `SET LOCAL ROLE etkan_app`); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(t.Context(), `SELECT set_config('app.current_org_id', $1, true)`, acBID.String()); err != nil {
		t.Fatalf("set org_id: %v", err)
	}
	var cCount, pCount int
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM gamification_challenges`).Scan(&cCount); err != nil {
		t.Fatalf("scan challenges: %v", err)
	}
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM gamification_profiles`).Scan(&pCount); err != nil {
		t.Fatalf("scan profiles: %v", err)
	}
	if cCount != 0 || pCount != 0 {
		t.Fatalf("RLS leak across Academies: challenges=%d profiles=%d", cCount, pCount)
	}

	// 10. Validation & FK edge cases (no 500s on bad references or invalid inputs).
	for _, tc := range []struct {
		label      string
		method     string
		path       string
		tok        string
		body       string
		wantStatus int
	}{
		{"invalid template", http.MethodPost, "/api/v1/academy/gamification/challenges", teacherTok, `{"subject_code":"quran","template":"bogus","title":"t","content_payload":{}}`, http.StatusBadRequest},
		{"xp > 500", http.MethodPost, "/api/v1/academy/gamification/challenges", teacherTok, `{"subject_code":"quran","template":"sequence","title":"t","xp_reward":501,"content_payload":{"items":["a","b"]}}`, http.StatusBadRequest},
		{"foreign student FK -> 404 not 500", http.MethodPost, "/api/v1/academy/gamification/challenges", teacherTok, `{"subject_code":"quran","template":"sequence","title":"t","assigned_student_id":"` + uuid.NewString() + `","content_payload":{"items":["a","b"]}}`, http.StatusNotFound},
		{"score > 100", http.MethodPost, "/api/v1/academy/gamification/challenges/" + arabicMatch.ID.String() + "/complete", childTok, `{"score_percent":101}`, http.StatusBadRequest},
		{"non-existent challenge -> 404", http.MethodPost, "/api/v1/academy/gamification/challenges/" + uuid.NewString() + "/complete", childTok, `{"score_percent":100}`, http.StatusNotFound},
		{"student cannot award attendance XP -> 403", http.MethodPost, "/api/v1/academy/gamification/attendance/" + uuid.NewString() + "/award", childTok, `{"student_id":"` + childID.String() + `"}`, http.StatusForbidden},
		{"other student cannot read child profile -> 403", http.MethodGet, "/api/v1/academy/gamification/profile?student_id=" + childID.String(), otherStudentTok, "", http.StatusForbidden},
		{"other student cannot update child privacy -> 403", http.MethodPatch, "/api/v1/academy/gamification/profile/privacy", otherStudentTok, `{"student_id":"` + childID.String() + `","leaderboard_opt_in":false,"display_mode":"pseudonym"}`, http.StatusForbidden},
	} {
		r := doReq(hostA, tc.method, tc.path, tc.tok, tc.body)
		r.Body.Close()
		if r.StatusCode != tc.wantStatus {
			t.Fatalf("%s: expected %d, got %d", tc.label, tc.wantStatus, r.StatusCode)
		}
	}

	// 11. Practice challenge awards XP once per calendar day, and awards again next day!
	pReplaySameDay := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges/"+arabicMatch.ID.String()+"/complete", childTok, `{"score_percent":100}`)
	var pSame gamapp.CompletionResult
	if err := json.NewDecoder(pReplaySameDay.Body).Decode(&pSame); err != nil {
		t.Fatalf("decode practice same day: %v", err)
	}
	pReplaySameDay.Body.Close()
	if !pSame.AlreadyAwarded || pSame.XPAwarded != 0 {
		t.Fatalf("expected same-day practice replay -> already_awarded=true, got %+v", pSame)
	}
	clk.Advance(24 * time.Hour)
	pNextDay := doReq(hostA, http.MethodPost, "/api/v1/academy/gamification/challenges/"+arabicMatch.ID.String()+"/complete", childTok, `{"score_percent":100}`)
	var pNext gamapp.CompletionResult
	if err := json.NewDecoder(pNextDay.Body).Decode(&pNext); err != nil {
		t.Fatalf("decode practice next day: %v", err)
	}
	pNextDay.Body.Close()
	if pNext.AlreadyAwarded || pNext.XPAwarded != 50 || pNext.Profile.CurrentStreak != 3 {
		t.Fatalf("expected next-day practice award +50 XP & streak=3, got %+v", pNext)
	}

	// 12. Opting out of leaderboard removes student from GET /leaderboard.
	optOut := doReq(hostA, http.MethodPatch, "/api/v1/academy/gamification/profile/privacy", childTok, `{"leaderboard_opt_in":false,"display_mode":"pseudonym"}`)
	optOut.Body.Close()
	lbEmpty := doReq(hostA, http.MethodGet, "/api/v1/academy/gamification/leaderboard", childTok, "")
	var lbEmptyBody struct {
		Leaderboard []gamdomain.LeaderboardEntry `json:"leaderboard"`
	}
	if err := json.NewDecoder(lbEmpty.Body).Decode(&lbEmptyBody); err != nil {
		t.Fatalf("decode empty lb: %v", err)
	}
	lbEmpty.Body.Close()
	if len(lbEmptyBody.Leaderboard) != 0 {
		t.Fatalf("expected opted-out student removed from leaderboard, got %+v", lbEmptyBody.Leaderboard)
	}

	// 13. Composite FK ON DELETE SET NULL (challenge_id) succeeds without violating org_id NOT NULL.
	if _, err := pool.Exec(t.Context(), `DELETE FROM gamification_challenges WHERE org_id = $1 AND id = $2`, acAID, quranSeq.ID); err != nil {
		t.Fatalf("expected deleting challenge with completions to SET NULL challenge_id cleanly, got %v", err)
	}

	// 14. Unlinking Guardian immediately revokes Guardian access to Child's gamification profile.
	if _, err := pool.Exec(t.Context(), `DELETE FROM identity_guardian_children WHERE org_id = $1 AND guardian_user_id = $2 AND child_user_id = $3`, acAID, guardianID, childID); err != nil {
		t.Fatalf("unlink guardian: %v", err)
	}
	gAfterUnlink := doReq(hostA, http.MethodGet, "/api/v1/academy/gamification/profile?student_id="+childID.String(), guardianTok, "")
	gAfterUnlink.Body.Close()
	if gAfterUnlink.StatusCode != http.StatusForbidden {
		t.Fatalf("expected unlinked guardian profile read -> 403, got %d", gAfterUnlink.StatusCode)
	}
}
