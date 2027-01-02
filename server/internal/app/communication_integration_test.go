package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/etkan/server/internal/shared/contracts/storage"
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

func TestCommunicationWebSocketOriginAuthAndFanOut(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	testRedis := testkit.OpenTestRedis(t)
	clk := testkit.NewFakeClock(time.Date(2027, 3, 2, 12, 0, 0, 0, time.UTC))
	channelPrefix := "etkan:test:" + testRedis.Prefix + ":ws:"

	a, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:        "etkan.com",
			CORSOrigins:       []string{"https://ws-a.etkan.com"},
			ChatChannelPrefix: channelPrefix,
		},
		etkanapp.ExternalPorts{
			DB:      pool,
			Redis:   testRedis.Client,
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
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("register %s: got %d", slug, r.StatusCode)
		}
		var ac academycontracts.AcademyView
		if err := json.NewDecoder(r.Body).Decode(&ac); err != nil {
			t.Fatalf("decode academy: %v", err)
		}
		return uuid.MustParse(ac.ID), slug + ".etkan.com"
	}
	acAID, hostA := regAc("WS Academy A", "ws-a")
	acBID, hostB := regAc("WS Academy B", "ws-b")

	seedMember := func(orgID uuid.UUID, email, role string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, orgID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := a.Academy.AssignRoleByCode(t.Context(), orgID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		tok, err := a.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: orgID, UserType: "tenant_user"})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerATok := seedMember(acAID, "owner@ws-a.etkan.com", "owner")
	_, teacherATok := seedMember(acAID, "teacher@ws-a.etkan.com", "teacher")
	studentAID, studentATok := seedMember(acAID, "student@ws-a.etkan.com", "student")
	_, ownerBTok := seedMember(acBID, "owner@ws-b.etkan.com", "owner")

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/academy/communication/ws"

	// 1. Missing token -> 401.
	if conn, resp, dialErr := websocket.DefaultDialer.Dial(wsURL, http.Header{"Host": []string{hostA}}); dialErr == nil {
		_ = conn.Close()
		t.Fatal("expected unauthenticated /ws handshake to fail")
	} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		got := 0
		if resp != nil {
			got = resp.StatusCode
			_ = resp.Body.Close()
		}
		t.Fatalf("expected unauthenticated /ws -> 401, got %d (err=%v)", got, dialErr)
	} else {
		_ = resp.Body.Close()
	}

	// 2. Cross-tenant JWT (Academy B token on Academy A host) -> 403.
	if conn, resp, dialErr := websocket.DefaultDialer.Dial(wsURL, http.Header{"Host": []string{hostA}, "Authorization": []string{"Bearer " + ownerBTok}}); dialErr == nil {
		_ = conn.Close()
		t.Fatal("expected cross-tenant /ws handshake to fail")
	} else if resp == nil || resp.StatusCode != http.StatusForbidden {
		got := 0
		if resp != nil {
			got = resp.StatusCode
			_ = resp.Body.Close()
		}
		t.Fatalf("expected cross-tenant /ws -> 403, got %d (err=%v)", got, dialErr)
	} else {
		_ = resp.Body.Close()
	}

	// 3. Disallowed Origin -> 403.
	if conn, resp, dialErr := websocket.DefaultDialer.Dial(wsURL, http.Header{
		"Host":          []string{hostA},
		"Authorization": []string{"Bearer " + studentATok},
		"Origin":        []string{"https://evil.example.com"},
	}); dialErr == nil {
		_ = conn.Close()
		t.Fatal("expected disallowed Origin /ws handshake to fail")
	} else if resp == nil || resp.StatusCode != http.StatusForbidden {
		got := 0
		if resp != nil {
			got = resp.StatusCode
			_ = resp.Body.Close()
		}
		t.Fatalf("expected disallowed Origin /ws -> 403, got %d (err=%v)", got, dialErr)
	} else {
		_ = resp.Body.Close()
	}

	// 4. Allowed Origin + trailing slash normalization + multi-tab fan-out.
	dialOK := func(host, token, origin string) *websocket.Conn {
		t.Helper()
		hdr := http.Header{
			"Host":          []string{host},
			"Authorization": []string{"Bearer " + token},
		}
		if origin != "" {
			hdr.Set("Origin", origin)
		}
		conn, resp, dialErr := websocket.DefaultDialer.Dial(wsURL, hdr)
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if dialErr != nil {
			t.Fatalf("dial ws (%s, origin=%s): %v", host, origin, dialErr)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	readFrame := func(conn *websocket.Conn, label string) string {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, raw, readErr := conn.ReadMessage()
		if readErr != nil {
			t.Fatalf("read ws (%s): %v", label, readErr)
		}
		return string(raw)
	}

	tab1 := dialOK(hostA, studentATok, "https://ws-a.etkan.com")
	tab2 := dialOK(hostA, studentATok, "https://ws-a.etkan.com")
	academyBWS := dialOK(hostB, ownerBTok, "")

	dmResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", teacherATok, `{"recipient_user_id":"`+studentAID.String()+`"}`)
	var dm commapp.ConversationView
	if err := json.NewDecoder(dmResp.Body).Decode(&dm); err != nil {
		t.Fatalf("decode dm: %v", err)
	}
	_ = dmResp.Body.Close()

	m1Resp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+dm.ID+"/messages", teacherATok, `{"body":"first-tab-fanout"}`)
	_ = m1Resp.Body.Close()
	if f1, f2 := readFrame(tab1, "tab1"), readFrame(tab2, "tab2"); !strings.Contains(f1, "first-tab-fanout") || !strings.Contains(f2, "first-tab-fanout") {
		t.Fatalf("expected both tabs to receive frame, got tab1=%q tab2=%q", f1, f2)
	}

	// Closing tab 1 must not disrupt tab 2.
	_ = tab1.Close()
	annResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/announcements", ownerATok, `{"title":"تعميم عاجل"}`)
	var ann commapp.ConversationView
	if err := json.NewDecoder(annResp.Body).Decode(&ann); err != nil {
		t.Fatalf("decode ann: %v", err)
	}
	_ = annResp.Body.Close()

	annMsgResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+ann.ID+"/messages", ownerATok, `{"body":"academy-wide-broadcast"}`)
	_ = annMsgResp.Body.Close()
	if f := readFrame(tab2, "tab2-announcement"); !strings.Contains(f, "academy-wide-broadcast") {
		t.Fatalf("expected surviving tab2 to receive announcement broadcast, got %q", f)
	}

	// Academy B must NOT receive Academy A's announcement broadcast.
	_ = academyBWS.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, leak, readErr := academyBWS.ReadMessage(); readErr == nil {
		t.Fatalf("tenant isolation breach on announcement broadcast: Academy B got %q", string(leak))
	}
}

func TestCommunicationConversationsClassGroupAndRBACEdgeCases(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	testRedis := testkit.OpenTestRedis(t)
	clk := testkit.NewFakeClock(time.Date(2027, 3, 3, 9, 0, 0, 0, time.UTC))

	a, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:        "etkan.com",
			CORSOrigins:       []string{"*"},
			ChatChannelPrefix: "etkan:test:" + testRedis.Prefix + ":rbac:",
		},
		etkanapp.ExternalPorts{
			DB:      pool,
			Redis:   testRedis.Client,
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
	acAID, hostA := regAc("Edge Academy A", "edge-a")
	acBID, hostB := regAc("Edge Academy B", "edge-b")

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

	_, ownerATok := seedMember(acAID, "owner@edge-a.etkan.com", "owner", nil)
	teacherA, teacherATok := seedMember(acAID, "ta@edge-a.etkan.com", "teacher", nil)
	_, teacherBTok := seedMember(acAID, "tb@edge-a.etkan.com", "teacher", nil)
	guardianID, guardianTok := seedMember(acAID, "g@edge-a.etkan.com", "guardian", nil)
	childID, childTok := seedMember(acAID, "", "student", &guardianID)
	_, outsiderStudentTok := seedMember(acAID, "outsider@edge-a.etkan.com", "student", nil)
	ownerB, ownerBTok := seedMember(acBID, "owner@edge-b.etkan.com", "owner", nil)
	teacherB, _ := seedMember(acBID, "tb@edge-b.etkan.com", "teacher", nil)

	// Custom role with ZERO chat permissions (auditor-like).
	noChatRoleResp := doReq(hostA, http.MethodPost, "/api/v1/academy/rbac/roles", ownerATok, `{"name":"مراقب بلا محادثة","description":"بدون صلاحيات محادثة","permissions":["groups.view_all"]}`)
	var noChatRole struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(noChatRoleResp.Body).Decode(&noChatRole); err != nil {
		t.Fatalf("decode no-chat role: %v", err)
	}
	noChatRoleResp.Body.Close()
	if noChatRoleResp.StatusCode != http.StatusCreated || noChatRole.Code == "" {
		t.Fatalf("create no-chat role: got %d code=%q", noChatRoleResp.StatusCode, noChatRole.Code)
	}
	_, noChatTok := seedMember(acAID, "nochat@edge-a.etkan.com", noChatRole.Code, nil)

	if _, err := pool.Exec(t.Context(), `INSERT INTO identity_guardian_children (org_id, guardian_user_id, child_user_id, relationship) VALUES ($1,$2,$3,'parent')`, acAID, guardianID, childID); err != nil {
		t.Fatalf("link guardian child: %v", err)
	}

	// 1. Self-DM -> 400.
	selfDM := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", teacherATok, `{"recipient_user_id":"`+teacherA.String()+`"}`)
	selfDM.Body.Close()
	if selfDM.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected self-DM -> 400, got %d", selfDM.StatusCode)
	}

	// 2. Cross-Academy DM recipient -> 404 (never leaks Academy B members).
	crossDM := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", teacherATok, `{"recipient_user_id":"`+ownerB.String()+`"}`)
	crossDM.Body.Close()
	if crossDM.StatusCode != http.StatusNotFound {
		t.Fatalf("expected cross-Academy recipient -> 404, got %d", crossDM.StatusCode)
	}

	// 3. Idempotent DM creation in both directions returns the EXACT same conversation ID.
	dm1Resp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", teacherATok, `{"recipient_user_id":"`+childID.String()+`"}`)
	var dm1 commapp.ConversationView
	if err := json.NewDecoder(dm1Resp.Body).Decode(&dm1); err != nil {
		t.Fatalf("decode dm1: %v", err)
	}
	dm1Resp.Body.Close()
	dm2Resp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", childTok, `{"recipient_user_id":"`+teacherA.String()+`"}`)
	var dm2 commapp.ConversationView
	if err := json.NewDecoder(dm2Resp.Body).Decode(&dm2); err != nil {
		t.Fatalf("decode dm2: %v", err)
	}
	dm2Resp.Body.Close()
	if dm1.ID != dm2.ID {
		t.Fatalf("expected symmetric idempotent DM id, got %s vs %s", dm1.ID, dm2.ID)
	}

	// 4. Member without chat.own or chat.moderate_all gets 403 across all chat endpoints.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/academy/communication/conversations", ""},
		{http.MethodPost, "/api/v1/academy/communication/conversations/direct", `{"recipient_user_id":"` + teacherA.String() + `"}`},
		{http.MethodGet, "/api/v1/academy/communication/conversations/" + dm1.ID + "/messages", ""},
		{http.MethodPost, "/api/v1/academy/communication/conversations/" + dm1.ID + "/messages", `{"body":"nope"}`},
		{http.MethodPost, "/api/v1/academy/communication/conversations/announcements", `{"title":"nope"}`},
	} {
		r := doReq(hostA, tc.method, tc.path, noChatTok, tc.body)
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected no-chat role %s %s -> 403, got %d", tc.method, tc.path, r.StatusCode)
		}
	}

	// 5. ClassGroup chat edge cases: cross-Academy 404, unrelated teacher 403, non-enrolled student 403,
	//    guardian auto-observes as read-only (200, read_only=true, post -> 403), idempotent ensure.
	cgAResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups", ownerATok, `{"name":"حلقة النور","subject_code":"quran","teacher_id":"`+teacherA.String()+`","max_students":4}`)
	var cgA academyapp.ClassGroupView
	if err := json.NewDecoder(cgAResp.Body).Decode(&cgA); err != nil {
		t.Fatalf("decode cgA: %v", err)
	}
	cgAResp.Body.Close()
	enr := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgA.ID+"/students", ownerATok, `{"student_id":"`+childID.String()+`"}`)
	enr.Body.Close()

	cgBResp := doReq(hostB, http.MethodPost, "/api/v1/academy/class-groups", ownerBTok, `{"name":"حلقة ب","subject_code":"quran","teacher_id":"`+teacherB.String()+`","max_students":4}`)
	var cgB academyapp.ClassGroupView
	if err := json.NewDecoder(cgBResp.Body).Decode(&cgB); err != nil {
		t.Fatalf("decode cgB: %v", err)
	}
	cgBResp.Body.Close()

	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/class-group/"+cgB.ID, teacherATok, ""); r.StatusCode != http.StatusNotFound {
		r.Body.Close()
		t.Fatalf("expected Academy B class group -> 404, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/class-group/"+cgA.ID, teacherBTok, ""); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("expected unrelated teacher ensure class group -> 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/class-group/"+cgA.ID, outsiderStudentTok, ""); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("expected non-enrolled student ensure class group -> 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}

	gEnsureResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/class-group/"+cgA.ID, guardianTok, "")
	var gCG commapp.ConversationView
	if err := json.NewDecoder(gEnsureResp.Body).Decode(&gCG); err != nil {
		t.Fatalf("decode guardian class group conv: %v", err)
	}
	gEnsureResp.Body.Close()
	if gEnsureResp.StatusCode != http.StatusOK || !gCG.ReadOnly {
		t.Fatalf("expected guardian class group conv 200 read_only=true, got %d %+v", gEnsureResp.StatusCode, gCG)
	}
	tEnsureResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/class-group/"+cgA.ID, teacherATok, "")
	var tCG commapp.ConversationView
	if err := json.NewDecoder(tEnsureResp.Body).Decode(&tCG); err != nil {
		t.Fatalf("decode teacher class group conv: %v", err)
	}
	tEnsureResp.Body.Close()
	if tCG.ID != gCG.ID || tCG.ReadOnly {
		t.Fatalf("expected same class group conv writable for teacher, got %+v vs %+v", tCG, gCG)
	}
	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+gCG.ID+"/messages", guardianTok, `{"body":"observer cannot post"}`); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("expected guardian write in class group -> 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+gCG.ID+"/messages", outsiderStudentTok, `{"body":"outsider cannot post"}`); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("expected non-enrolled student write in class group -> 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+gCG.ID+"/messages", childTok, `{"body":"السلام عليكم يا معلمي"}`); r.StatusCode != http.StatusCreated {
		r.Body.Close()
		t.Fatalf("expected enrolled student write in class group -> 201, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}

	// 6. Announcement RBAC: blank title 400, Student/Guardian 403, Teacher 201.
	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/announcements", ownerATok, `{"title":"   "}`); r.StatusCode != http.StatusBadRequest {
		r.Body.Close()
		t.Fatalf("expected blank announcement title -> 400, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	for _, tok := range []string{childTok, guardianTok} {
		if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/announcements", tok, `{"title":"Unauthorized"}`); r.StatusCode != http.StatusForbidden {
			r.Body.Close()
			t.Fatalf("expected student/guardian create announcement -> 403, got %d", r.StatusCode)
		} else {
			r.Body.Close()
		}
	}
	if r := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/announcements", teacherATok, `{"title":"موعد التسميع"}`); r.StatusCode != http.StatusCreated {
		r.Body.Close()
		t.Fatalf("expected teacher create announcement -> 201, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
}

func TestCommunicationStorageSafetyAndMessagePagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	testRedis := testkit.OpenTestRedis(t)
	storageSpy := testkit.NewStorageSpy()
	// Fixed clock ensures all 4 messages share the EXACT same created_at timestamp
	// so pagination tie-breaking (id DESC / id ASC) is genuinely exercised.
	clk := testkit.NewFakeClock(time.Date(2027, 3, 4, 8, 30, 0, 0, time.UTC))

	a, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:        "etkan.com",
			CORSOrigins:       []string{"*"},
			ChatChannelPrefix: "etkan:test:" + testRedis.Prefix + ":storage:",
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

	regResp := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Storage Academy","slug":"storage-a"}`)
	var ac academycontracts.AcademyView
	if err := json.NewDecoder(regResp.Body).Decode(&ac); err != nil {
		t.Fatalf("decode academy: %v", err)
	}
	regResp.Body.Close()
	acID := uuid.MustParse(ac.ID)
	hostA := "storage-a.etkan.com"

	seedMember := func(email, role string, primaryGuardianID *uuid.UUID) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if primaryGuardianID != nil {
			uname := "child_" + uid.String()[:8]
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, is_child, child_org_id, username, pin_hash, primary_guardian_id, first_name, last_name, status) VALUES ($1,true,$2,$3,'h',$4,'C','S','active')`, uid, acID, uname, *primaryGuardianID); err != nil {
				t.Fatalf("insert child: %v", err)
			}
		} else {
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
				t.Fatalf("insert user: %v", err)
			}
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, acID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := a.Academy.AssignRoleByCode(t.Context(), acID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		userType := "tenant_user"
		if primaryGuardianID != nil {
			userType = "child_profile"
		}
		tok, err := a.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: acID, UserType: userType})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerTok := seedMember("owner@storage-a.etkan.com", "owner", nil)
	_, teacherATok := seedMember("ta@storage-a.etkan.com", "teacher", nil)
	_, teacherBTok := seedMember("tb@storage-a.etkan.com", "teacher", nil)
	guardianID, guardianTok := seedMember("g@storage-a.etkan.com", "guardian", nil)
	childID, childTok := seedMember("", "student", &guardianID)
	if _, err := pool.Exec(t.Context(), `INSERT INTO identity_guardian_children (org_id, guardian_user_id, child_user_id, relationship) VALUES ($1,$2,$3,'parent')`, acID, guardianID, childID); err != nil {
		t.Fatalf("link guardian child: %v", err)
	}

	dmResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", teacherATok, `{"recipient_user_id":"`+childID.String()+`"}`)
	var dm commapp.ConversationView
	if err := json.NewDecoder(dmResp.Body).Decode(&dm); err != nil {
		t.Fatalf("decode dm: %v", err)
	}
	dmResp.Body.Close()

	annResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/announcements", ownerTok, `{"title":"إعلان"}`)
	var ann commapp.ConversationView
	if err := json.NewDecoder(annResp.Body).Decode(&ann); err != nil {
		t.Fatalf("decode ann: %v", err)
	}
	annResp.Body.Close()

	upload := func(convID, tok, msgType, filename, contentType, caption, dur string, data []byte) *http.Response {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("message_type", msgType)
		if caption != "" {
			_ = w.WriteField("body", caption)
		}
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

		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academy/communication/conversations/"+convID+"/attachments", &buf)
		if err != nil {
			t.Fatalf("new upload req: %v", err)
		}
		req.Host = hostA
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("upload: %v", err)
		}
		return resp
	}

	// 1. Unauthorized uploads MUST fail (403) before any bytes reach object storage.
	for _, tc := range []struct{ label, convID, tok string }{
		{"guardian observer", dm.ID, guardianTok},
		{"unrelated teacher", dm.ID, teacherBTok},
		{"student on announcement", ann.ID, childTok},
	} {
		r := upload(tc.convID, tc.tok, "voice_note", "blocked.webm", "audio/webm", "", "5", []byte("audio"))
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected %s upload -> 403, got %d", tc.label, r.StatusCode)
		}
	}

	// 2. Validation rejections (caption > 4000 runes, 0-byte file, negative duration) -> 400.
	rLong := upload(dm.ID, teacherATok, "voice_note", "long.webm", "audio/webm", strings.Repeat("ب", 4001), "5", []byte("audio"))
	rLong.Body.Close()
	if rLong.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 4001-rune caption upload -> 400, got %d", rLong.StatusCode)
	}
	rZero := upload(dm.ID, teacherATok, "voice_note", "empty.webm", "audio/webm", "", "5", []byte{})
	rZero.Body.Close()
	if rZero.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 0-byte upload -> 400, got %d", rZero.StatusCode)
	}
	rNegDur := upload(dm.ID, teacherATok, "voice_note", "neg.webm", "audio/webm", "", "-3", []byte("audio"))
	rNegDur.Body.Close()
	if rNegDur.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected negative duration upload -> 400, got %d", rNegDur.StatusCode)
	}

	// 3. Valid upload with path-traversal filename sanitizes storage key and persists bytes.
	rOK := upload(dm.ID, teacherATok, "voice_note", "../../tajweed.webm", "audio/webm;codecs=opus", "تلاوة ممتازة", "12", []byte("opus-data"))
	var saved commapp.MessageView
	if err := json.NewDecoder(rOK.Body).Decode(&saved); err != nil {
		t.Fatalf("decode saved attachment: %v", err)
	}
	rOK.Body.Close()
	if rOK.StatusCode != http.StatusCreated {
		t.Fatalf("expected sanitized upload -> 201, got %d", rOK.StatusCode)
	}
	if strings.Contains(saved.AttachmentKey, "..") || !strings.HasSuffix(saved.AttachmentKey, "/tajweed.webm") {
		t.Fatalf("expected path-traversal stripped from key, got %q", saved.AttachmentKey)
	}
	if _, ok := storageSpy.Get("media", saved.AttachmentKey); !ok {
		t.Fatalf("expected uploaded bytes stored at key %q", saved.AttachmentKey)
	}

	// 4. Latest-N pagination with IDENTICAL created_at timestamps returns newest 2 in chronological ASC order.
	for _, body := range []string{"msg-1", "msg-2", "msg-3", "msg-4"} {
		mr := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/"+dm.ID+"/messages", teacherATok, `{"body":"`+body+`"}`)
		mr.Body.Close()
		if mr.StatusCode != http.StatusCreated {
			t.Fatalf("send %s: got %d", body, mr.StatusCode)
		}
	}
	pageResp := doReq(hostA, http.MethodGet, "/api/v1/academy/communication/conversations/"+dm.ID+"/messages?limit=2", teacherATok, "")
	var paged struct {
		Messages []commapp.MessageView `json:"messages"`
	}
	if err := json.NewDecoder(pageResp.Body).Decode(&paged); err != nil {
		t.Fatalf("decode paged messages: %v", err)
	}
	pageResp.Body.Close()
	if pageResp.StatusCode != http.StatusOK || len(paged.Messages) != 2 || paged.Messages[0].Body != "msg-3" || paged.Messages[1].Body != "msg-4" {
		t.Fatalf("expected newest 2 messages [msg-3, msg-4] in ASC order with tied timestamps, got %+v", paged.Messages)
	}

	// Invalid limit query values (negative / >200 / non-numeric) clamp safely without error.
	for _, q := range []string{"limit=-5", "limit=999", "limit=abc"} {
		lr := doReq(hostA, http.MethodGet, "/api/v1/academy/communication/conversations/"+dm.ID+"/messages?"+q, teacherATok, "")
		var all struct {
			Messages []commapp.MessageView `json:"messages"`
		}
		if err := json.NewDecoder(lr.Body).Decode(&all); err != nil {
			t.Fatalf("decode clamped %s: %v", q, err)
		}
		lr.Body.Close()
		if lr.StatusCode != http.StatusOK || len(all.Messages) != 5 {
			t.Fatalf("expected %s -> 200 with all 5 messages, got status=%d count=%d", q, lr.StatusCode, len(all.Messages))
		}
	}
}

type failingUploadStorage struct {
	*testkit.StorageSpy
	err error
}

func (f *failingUploadStorage) Upload(_ context.Context, _ storage.UploadInput) (storage.UploadResult, error) {
	return storage.UploadResult{}, f.err
}

func TestCommunicationStorageFailureDoesNotPersistMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	testRedis := testkit.OpenTestRedis(t)
	clk := testkit.NewFakeClock(time.Date(2027, 3, 5, 10, 0, 0, 0, time.UTC))

	a, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:        "etkan.com",
			CORSOrigins:       []string{"*"},
			ChatChannelPrefix: "etkan:test:" + testRedis.Prefix + ":sfail:",
		},
		etkanapp.ExternalPorts{
			DB:      pool,
			Redis:   testRedis.Client,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: &failingUploadStorage{StorageSpy: testkit.NewStorageSpy(), err: errors.New("r2 outage")},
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

	regResp := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Fail Storage Academy","slug":"sfail-a"}`)
	var ac academycontracts.AcademyView
	if err := json.NewDecoder(regResp.Body).Decode(&ac); err != nil {
		t.Fatalf("decode academy: %v", err)
	}
	regResp.Body.Close()
	acID := uuid.MustParse(ac.ID)
	hostA := "sfail-a.etkan.com"

	seedAdult := func(email, role string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, acID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := a.Academy.AssignRoleByCode(t.Context(), acID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		tok, err := a.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: acID, UserType: "tenant_user"})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}
	_, teacherTok := seedAdult("ta@sfail-a.etkan.com", "teacher")
	studentID, _ := seedAdult("s@sfail-a.etkan.com", "student")

	dmResp := doReq(hostA, http.MethodPost, "/api/v1/academy/communication/conversations/direct", teacherTok, `{"recipient_user_id":"`+studentID.String()+`"}`)
	var dm commapp.ConversationView
	if err := json.NewDecoder(dmResp.Body).Decode(&dm); err != nil {
		t.Fatalf("decode dm: %v", err)
	}
	dmResp.Body.Close()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("message_type", "voice_note")
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="note.webm"`)
	h.Set("Content-Type", "audio/webm")
	part, err := w.CreatePart(h)
	if err != nil {
		t.Fatalf("create multipart: %v", err)
	}
	_, _ = part.Write([]byte("audio-bytes"))
	_ = w.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academy/communication/conversations/"+dm.ID+"/attachments", &buf)
	if err != nil {
		t.Fatalf("new upload req: %v", err)
	}
	req.Host = hostA
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+teacherTok)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected storage failure -> 500, got %d", resp.StatusCode)
	}

	histResp := doReq(hostA, http.MethodGet, "/api/v1/academy/communication/conversations/"+dm.ID+"/messages", teacherTok, "")
	var hist struct {
		Messages []commapp.MessageView `json:"messages"`
	}
	if err := json.NewDecoder(histResp.Body).Decode(&hist); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	histResp.Body.Close()
	if len(hist.Messages) != 0 {
		t.Fatalf("expected 0 orphan messages persisted after storage failure, got %d", len(hist.Messages))
	}
}
