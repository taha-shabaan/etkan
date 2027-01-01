package app_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	academyapp "github.com/etkan/server/internal/modules/academy/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	commapp "github.com/etkan/server/internal/modules/communication/app"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

func TestCommunicationChildSafeChatWebSocketsAndRedis(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	testRedis := testkit.OpenTestRedis(t)
	storageSpy := testkit.NewStorageSpy()
	clk := testkit.NewFakeClock(time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC))
	channelPrefix := "etkan:test:" + testRedis.Prefix + ":chat:"

	newNode := func() (*etkanapp.Application, *httptest.Server) {
		a, err := etkanapp.New(
			etkanapp.Options{
				BaseDomain:        "etkan.com",
				CORSOrigins:       []string{"*"},
				ChatChannelPrefix: channelPrefix,
			},
			etkanapp.ExternalPorts{
				DB:      pool,
				Redis:   testRedis.Client,
				Clock:   clk,
				Email:   testkit.NewEmailSpy(),
				Storage: storageSpy,
			},
		)
		if err != nil {
			t.Fatalf("bootstrap app node: %v", err)
		}
		t.Cleanup(a.Close)
		s := httptest.NewServer(a.Router)
		t.Cleanup(s.Close)
		return a, s
	}

	app1, srv1 := newNode()
	_, srv2 := newNode() // Second independent server instance sharing Redis Pub/Sub!

	client := srv1.Client()
	doReq := func(baseURL, host, method, path, token, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, baseURL+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Host = host
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	// Register Academy A & Academy B.
	regAc := func(name, slug string) (uuid.UUID, string) {
		r := doReq(srv1.URL, "etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"`+name+`","slug":"`+slug+`"}`)
		defer r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("register %s: got %d", slug, r.StatusCode)
		}
		var ac academycontracts.AcademyView
		if err := json.NewDecoder(r.Body).Decode(&ac); err != nil {
			t.Fatalf("decode academy: %v", err)
		}
		return uuid.MustParse(ac.ID), slug + ".etkan.com"
	}
	acAID, hostA := regAc("Chat Academy A", "chat-a")
	acBID, hostB := regAc("Chat Academy B", "chat-b")

	seedMember := func(orgID uuid.UUID, email, role string, primaryGuardianID *uuid.UUID) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if primaryGuardianID != nil {
			uname := "child_" + uid.String()[:8]
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, is_child, child_org_id, username, pin_hash, primary_guardian_id, first_name, last_name, status) VALUES ($1,true,$2,$3,'h',$4,'C','S','active')`, uid, orgID, uname, *primaryGuardianID); err != nil {
				t.Fatalf("insert child: %v", err)
			}
		} else {
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
				t.Fatalf("insert user: %v", err)
			}
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, orgID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := app1.Academy.AssignRoleByCode(t.Context(), orgID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		userType := "tenant_user"
		if primaryGuardianID != nil {
			userType = "child_profile"
		}
		tok, err := app1.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: orgID, UserType: userType})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerATok := seedMember(acAID, "owner@chat-a.etkan.com", "owner", nil)
	teacherA, teacherATok := seedMember(acAID, "ta@chat-a.etkan.com", "teacher", nil)
	_, teacherBTok := seedMember(acAID, "tb@chat-a.etkan.com", "teacher", nil)
	guardianID, guardianTok := seedMember(acAID, "g@chat-a.etkan.com", "guardian", nil)
	childID, childTok := seedMember(acAID, "", "student", &guardianID)
	student2ID, student2Tok := seedMember(acAID, "s2@chat-a.etkan.com", "student", nil)
	_, ownerBTok := seedMember(acBID, "owner@chat-b.etkan.com", "owner", nil)

	// Link Guardian -> Child inside Academy A.
	if _, err := pool.Exec(t.Context(), `INSERT INTO identity_guardian_children (org_id, guardian_user_id, child_user_id, relationship) VALUES ($1,$2,$3,'parent')`, acAID, guardianID, childID); err != nil {
		t.Fatalf("link guardian child: %v", err)
	}

	// 1. Child-Safety: Student-to-Student DM MUST be rejected with 403 Forbidden.
	s2s := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", childTok, `{"recipient_user_id":"`+student2ID.String()+`"}`)
	s2s.Body.Close()
	if s2s.StatusCode != http.StatusForbidden {
		t.Fatalf("expected Student-to-Student DM -> 403 Forbidden, got %d", s2s.StatusCode)
	}
	s2sRev := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", student2Tok, `{"recipient_user_id":"`+childID.String()+`"}`)
	s2sRev.Body.Close()
	if s2sRev.StatusCode != http.StatusForbidden {
		t.Fatalf("expected reverse Student-to-Student DM -> 403 Forbidden, got %d", s2sRev.StatusCode)
	}

	// 2. Teacher A initiates direct conversation with Child Profile -> 201 Created.
	dmResp := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", teacherATok, `{"recipient_user_id":"`+childID.String()+`"}`)
	var dmConv commapp.ConversationView
	if err := json.NewDecoder(dmResp.Body).Decode(&dmConv); err != nil {
		t.Fatalf("decode dm conv: %v", err)
	}
	dmResp.Body.Close()
	if dmResp.StatusCode != http.StatusCreated || dmConv.Kind != "direct" {
		t.Fatalf("expected 201 direct conv, got %d %+v", dmResp.StatusCode, dmConv)
	}

	// 3. Connect WebSockets across TWO server instances (Child on srv1, Guardian on srv2, Academy B on srv2).
	dialWS := func(srvURL, host, token string) *websocket.Conn {
		t.Helper()
		wsURL := "ws" + strings.TrimPrefix(srvURL, "http") + "/api/v1/academy/communication/ws"
		hdr := http.Header{
			"Host":          []string{host},
			"Authorization": []string{"Bearer " + token},
		}
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL, hdr)
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err != nil {
			t.Fatalf("dial ws %s (%s): %v", wsURL, host, err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}

	childWS := dialWS(srv1.URL, hostA, childTok)
	guardianWS := dialWS(srv2.URL, hostA, guardianTok)
	otherAcademyWS := dialWS(srv2.URL, hostB, ownerBTok)

	// Teacher sends text message on srv1 -> Child (srv1) AND Guardian (srv2 via Redis Pub/Sub!) receive it.
	msgResp := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+dmConv.ID+"/messages", teacherATok, `{"body":"أحسنت في تلاوة سورة الملك"}`)
	var sentMsg commapp.MessageView
	if err := json.NewDecoder(msgResp.Body).Decode(&sentMsg); err != nil {
		t.Fatalf("decode sent message: %v", err)
	}
	msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusCreated {
		t.Fatalf("send text message: got %d", msgResp.StatusCode)
	}

	readWSFrame := func(conn *websocket.Conn, label string) string {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read ws frame (%s): %v", label, err)
		}
		return string(raw)
	}
	childFrame := readWSFrame(childWS, "child@srv1")
	guardianFrame := readWSFrame(guardianWS, "guardian@srv2-via-redis")
	if !strings.Contains(childFrame, sentMsg.ID) || !strings.Contains(guardianFrame, sentMsg.ID) {
		t.Fatalf("expected both child & guardian to receive message %s, got child=%q guardian=%q", sentMsg.ID, childFrame, guardianFrame)
	}

	// Academy B WebSocket MUST NOT receive Academy A's message (strict tenant isolation).
	_ = otherAcademyWS.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, leak, err := otherAcademyWS.ReadMessage(); err == nil {
		t.Fatalf("tenant isolation breach: Academy B received frame %q", string(leak))
	}

	// 4. Guardian auto-visibility: lists Child's DM (read_only=true), reads history, and cannot post as observer (403).
	gList := doReq(srv1.URL, hostA, http.MethodGet, "/api/v1/academy/communication/conversations", guardianTok, "")
	var gConvs struct {
		Conversations []commapp.ConversationView `json:"conversations"`
	}
	if err := json.NewDecoder(gList.Body).Decode(&gConvs); err != nil {
		t.Fatalf("decode guardian conversations: %v", err)
	}
	gList.Body.Close()
	if len(gConvs.Conversations) != 1 || gConvs.Conversations[0].ID != dmConv.ID || !gConvs.Conversations[0].ReadOnly {
		t.Fatalf("expected guardian to auto-observe child DM as read-only, got %+v", gConvs.Conversations)
	}

	gMsgs := doReq(srv1.URL, hostA, http.MethodGet, "/api/v1/academy/communication/conversations/"+dmConv.ID+"/messages", guardianTok, "")
	var history struct {
		Messages []commapp.MessageView `json:"messages"`
	}
	if err := json.NewDecoder(gMsgs.Body).Decode(&history); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	gMsgs.Body.Close()
	if gMsgs.StatusCode != http.StatusOK || len(history.Messages) != 1 {
		t.Fatalf("expected guardian to read 1 message, got status=%d count=%d", gMsgs.StatusCode, len(history.Messages))
	}

	gPost := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+dmConv.ID+"/messages", guardianTok, `{"body":"should fail"}`)
	gPost.Body.Close()
	if gPost.StatusCode != http.StatusForbidden {
		t.Fatalf("expected observer guardian write -> 403, got %d", gPost.StatusCode)
	}

	// Unrelated Teacher B cannot read Teacher A <-> Child DM (403).
	tbRead := doReq(srv1.URL, hostA, http.MethodGet, "/api/v1/academy/communication/conversations/"+dmConv.ID+"/messages", teacherBTok, "")
	tbRead.Body.Close()
	if tbRead.StatusCode != http.StatusForbidden {
		t.Fatalf("expected unrelated Teacher B read -> 403, got %d", tbRead.StatusCode)
	}

	// 5. Voice note upload (audio/webm via storage.Client) persists, broadcasts, and reloads.
	uploadPart := func(convID, tok, msgType, filename, contentType string, data []byte, dur string) *http.Response {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("message_type", msgType)
		_ = w.WriteField("body", "ملاحظة تجويد صوتية")
		if dur != "" {
			_ = w.WriteField("duration_seconds", dur)
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
		h.Set("Content-Type", contentType)
		part, err := w.CreatePart(h)
		if err != nil {
			t.Fatalf("create multipart: %v", err)
		}
		_, _ = part.Write(data)
		_ = w.Close()

		req, err := http.NewRequest(http.MethodPost, srv1.URL+"/api/v1/academy/communication/conversations/"+convID+"/attachments", &buf)
		if err != nil {
			t.Fatalf("new upload req: %v", err)
		}
		req.Host = hostA
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("upload attachment: %v", err)
		}
		return resp
	}

	badUpload := uploadPart(dmConv.ID, teacherATok, "voice_note", "evil.html", "text/html", []byte("<html>"), "5")
	badUpload.Body.Close()
	if badUpload.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected unsupported attachment MIME -> 400, got %d", badUpload.StatusCode)
	}

	voiceResp := uploadPart(dmConv.ID, teacherATok, "voice_note", "tajweed.webm", "audio/webm", []byte("fake-opus-audio-bytes"), "24")
	var voiceMsg commapp.MessageView
	if err := json.NewDecoder(voiceResp.Body).Decode(&voiceMsg); err != nil {
		t.Fatalf("decode voice msg: %v", err)
	}
	voiceResp.Body.Close()
	if voiceResp.StatusCode != http.StatusCreated || voiceMsg.MessageType != "voice_note" || voiceMsg.AttachmentKey == "" || voiceMsg.DurationSeconds != 24 {
		t.Fatalf("unexpected voice note response: status=%d %+v", voiceResp.StatusCode, voiceMsg)
	}
	voiceFrame := readWSFrame(guardianWS, "guardian-voice-note")
	if !strings.Contains(voiceFrame, voiceMsg.ID) {
		t.Fatalf("expected guardian WS to receive voice note %s, got %q", voiceMsg.ID, voiceFrame)
	}

	// 6. ClassGroup chat + One-Way Announcements (students read, cannot post -> 403).
	cgResp := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/class-groups", ownerATok, `{"name":"حلقة الفجر","subject_code":"quran","teacher_id":"`+teacherA.String()+`","max_students":4}`)
	var cg academyapp.ClassGroupView
	if err := json.NewDecoder(cgResp.Body).Decode(&cg); err != nil {
		t.Fatalf("decode class group: %v", err)
	}
	_ = cgResp.Body.Close()
	enr := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cg.ID+"/students", ownerATok, `{"student_id":"`+childID.String()+`"}`)
	_ = enr.Body.Close()
	cgChat := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/class-group/"+cg.ID, teacherATok, "")
	_ = cgChat.Body.Close()
	if cgChat.StatusCode != http.StatusOK {
		t.Fatalf("ensure class group chat: got %d", cgChat.StatusCode)
	}

	annResp := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/announcements", ownerATok, `{"title":"إعلانات رمضان"}`)
	var annConv commapp.ConversationView
	if err := json.NewDecoder(annResp.Body).Decode(&annConv); err != nil {
		t.Fatalf("decode announcement: %v", err)
	}
	_ = annResp.Body.Close()
	if annResp.StatusCode != http.StatusCreated {
		t.Fatalf("create announcement: got %d", annResp.StatusCode)
	}
	annPost := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+annConv.ID+"/messages", ownerATok, `{"body":"تبدأ الحصص الساعة ٤ عصراً"}`)
	annPost.Body.Close()
	if annPost.StatusCode != http.StatusCreated {
		t.Fatalf("owner post announcement: got %d", annPost.StatusCode)
	}
	studentAnnPost := doReq(srv1.URL, hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+annConv.ID+"/messages", childTok, `{"body":"reply"}`)
	studentAnnPost.Body.Close()
	if studentAnnPost.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student reply to announcement -> 403, got %d", studentAnnPost.StatusCode)
	}

	// 7. Moderation (chat.moderate_all): Owner sees all Academy conversations; regular teacher gets 403.
	modDeny := doReq(srv1.URL, hostA, http.MethodGet, "/api/v1/academy/communication/conversations?scope=all", teacherBTok, "")
	modDeny.Body.Close()
	if modDeny.StatusCode != http.StatusForbidden {
		t.Fatalf("expected teacher without chat.moderate_all -> 403, got %d", modDeny.StatusCode)
	}
	modOK := doReq(srv1.URL, hostA, http.MethodGet, "/api/v1/academy/communication/conversations?scope=all", ownerATok, "")
	var modList struct {
		Conversations []commapp.ConversationView `json:"conversations"`
	}
	if err := json.NewDecoder(modOK.Body).Decode(&modList); err != nil {
		t.Fatalf("decode moderated conversations: %v", err)
	}
	modOK.Body.Close()
	if modOK.StatusCode != http.StatusOK || len(modList.Conversations) < 3 {
		t.Fatalf("expected owner moderation to list all 3 conversations, got status=%d count=%d", modOK.StatusCode, len(modList.Conversations))
	}

	// 8. Cross-Academy RLS isolation under SET LOCAL ROLE etkan_app.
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
	var cCount, pCount, mCount int
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM communication_conversations`).Scan(&cCount); err != nil {
		t.Fatalf("scan conversations: %v", err)
	}
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM communication_participants`).Scan(&pCount); err != nil {
		t.Fatalf("scan participants: %v", err)
	}
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM communication_messages`).Scan(&mCount); err != nil {
		t.Fatalf("scan messages: %v", err)
	}
	if cCount != 0 || pCount != 0 || mCount != 0 {
		t.Fatalf("RLS leak across Academies: convs=%d parts=%d msgs=%d", cCount, pCount, mCount)
	}

	// 9. Unlinking Guardian revokes read access immediately (no stale observer rows).
	if _, err := pool.Exec(t.Context(), `DELETE FROM identity_guardian_children WHERE org_id = $1 AND guardian_user_id = $2 AND child_user_id = $3`, acAID, guardianID, childID); err != nil {
		t.Fatalf("unlink guardian: %v", err)
	}
	afterUnlink := doReq(srv1.URL, hostA, http.MethodGet, "/api/v1/academy/communication/conversations/"+dmConv.ID+"/messages", guardianTok, "")
	_ = afterUnlink.Body.Close()
	if afterUnlink.StatusCode != http.StatusForbidden {
		t.Fatalf("expected unlinked guardian read -> 403, got %d", afterUnlink.StatusCode)
	}
}
