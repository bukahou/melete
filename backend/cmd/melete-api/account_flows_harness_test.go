package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/mailer/smtptest"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 注册、找回、凭设定码设密码、改密码、验证邮箱这几条流程的测试共用的东西：全部经对外的接口，信经真的 SMTP 到收信端。

// visitor 一台设备：从哪来、用什么语言、登录着没有、存着的设备凭据。
type visitor struct {
	source, lang   string
	access, device string
}

type body map[string]any

// reply 一次回答：成功与没做成的字段都在里面。
type reply struct {
	status     int
	raw        string
	Reason     string
	Message    string
	RetryAfter int
	Problems   []struct {
		Problem string
		Limit   int
	}
	ReauthMethod string

	Session *struct {
		AccessToken, RefreshToken, AccountID, Display string
		Device                                        struct{ Credential string }
	}
	Device           struct{ Credential string }
	PasswordBreached bool
	Email, Name      string
	RecentAuthFor    int
}

func (r reply) in() signedIn {
	return signedIn{r.Session.AccountID, r.Session.AccessToken, r.Session.RefreshToken}
}

// send 调一个接口；/auth/ 与 /admin/ 下的回答都不许缓存，每次都核对。
func (e *loginEnv) send(v visitor, method, path string, payload body) reply {
	e.t.Helper()
	if payload == nil {
		payload = body{}
	}
	if v.device != "" {
		payload["deviceCredential"] = v.device
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatal(err)
	}
	req, err := http.NewRequest(method, e.url+apiBase+path, bytes.NewReader(raw))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for name, value := range map[string]string{clientsource.Header: v.source, "Accept-Language": v.lang} {
		if value != "" {
			req.Header.Set(name, value)
		}
	}
	if v.access != "" {
		req.Header.Set("Authorization", "Bearer "+v.access)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	if (strings.HasPrefix(path, "/auth/") || strings.HasPrefix(path, "/admin/")) && resp.StatusCode != http.StatusNotFound && resp.Header.Get("Cache-Control") != "no-store" {
		e.t.Errorf("%s 的回答能被缓存", path)
	}
	out := reply{status: resp.StatusCode, raw: string(answer)}
	if len(answer) > 0 {
		if err := json.Unmarshal(answer, &out); err != nil {
			e.t.Fatalf("%s：%d %s：%v", path, out.status, answer, err)
		}
	}
	return out
}

func (e *loginEnv) post(v visitor, path string, payload body) reply {
	e.t.Helper()
	return e.send(v, http.MethodPost, path, payload)
}

// mustPost 必须是这个状态。
func (e *loginEnv) mustPost(want int, v visitor, path string, payload body) reply {
	e.t.Helper()
	out := e.post(v, path, payload)
	if out.status != want {
		e.t.Fatalf("%s：%d %s，期望 %d", path, out.status, out.raw, want)
	}
	return out
}

// refused 必须没做成，而且是这个状态与原因。
func (e *loginEnv) refused(status int, reason string, v visitor, path string, payload body) reply {
	e.t.Helper()
	out := e.post(v, path, payload)
	if out.status != status || out.Reason != reason || out.Message == "" {
		e.t.Errorf("%s：%d %s，期望 %d %s", path, out.status, out.raw, status, reason)
	}
	return out
}

func (e *loginEnv) visitor(n int) visitor { return visitor{source: e.source(n), lang: "zh"} }

func (e *loginEnv) address(label string) string { return e.tag + "-" + label + "@example.test" }

// usernameOf 直接写进库的账号，内部的唯一值是这个：⛔ 不能用来登录。
func (e *loginEnv) usernameOf(label string) string { return e.tag + "-" + label }

var (
	sixDigits  = regexp.MustCompile(`(?m)^    (\d{6})$`)
	linkInMail = regexp.MustCompile(`https://web\.example\.test/auth/recovery#token=(\S+)`)
)

// codeIn 信里的 6 位验证码；linkIn 链接里的随机串。
func codeIn(t *testing.T, letter smtptest.Letter) string {
	t.Helper()
	found := sixDigits.FindStringSubmatch(letter.Text)
	if found == nil {
		t.Fatalf("信里没有验证码：%s\n%s", letter.Subject, letter.Text)
	}
	return found[1]
}

func linkIn(t *testing.T, letter smtptest.Letter) string {
	t.Helper()
	found := linkInMail.FindStringSubmatch(letter.Text)
	if found == nil {
		t.Fatalf("信里没有链接：%s\n%s", letter.Subject, letter.Text)
	}
	return found[1]
}

// nextLetter 等下一封信，核对寄给谁、标题是什么。
func (e *loginEnv) nextLetter(to, subject string) smtptest.Letter {
	e.t.Helper()
	letter := e.mail.Next()
	if letter.To != to || letter.Subject != subject {
		e.t.Fatalf("来的信是给 %s 的「%s」，期望给 %s 的「%s」", letter.To, letter.Subject, to, subject)
	}
	return letter
}

// wrongCode 一定不对的验证码。
func wrongCode(right string) string {
	if right == "000000" {
		return "000001"
	}
	return "000000"
}

// later 过了这么久：把本用例的计数往前挪。寄信的间隔、次数的窗口都看它。
func (e *loginEnv) later(d time.Duration) {
	e.t.Helper()
	seconds := int(d / time.Second)
	e.exec("UPDATE idp_local_counters SET decay_from = decay_from - ?, first_fail_at = first_fail_at - ? WHERE counter_key LIKE ? OR counter_key LIKE ?",
		seconds, seconds, "%"+e.tag+"%", "%"+e.network()+"%")
	// 登录过的设备申请找回的那几份，键里只有账号编号
	var ids [][]byte
	if err := e.db.Select(&ids, "SELECT id FROM users WHERE "+mineOnly, e.mine()...); err != nil {
		e.t.Fatal(err)
	}
	for _, raw := range ids {
		id, err := userid.Decode(raw)
		if err != nil {
			e.t.Fatal(err)
		}
		e.exec("UPDATE idp_local_counters SET decay_from = decay_from - ?, first_fail_at = first_fail_at - ? WHERE counter_key LIKE ?", seconds, seconds, "%"+id+"%")
	}
}

// localAccount 一个有密码、有验证过的邮箱的账号，已经在 devices 台设备上登录。
type localAccount struct {
	id, email string
	devices   []visitor
	refresh   []string
}

func (e *loginEnv) localAccount(label string, devices int) localAccount {
	e.t.Helper()
	email, id := e.seedPasswordAccount(label, goodPassword)
	a := localAccount{id: id, email: email}
	for i := range devices {
		in := e.mustLogIn(e.source(100+i), email, goodPassword, "")
		a.devices = append(a.devices, visitor{source: e.source(100 + i), lang: "zh", access: in.AccessToken, device: in.Device.Credential})
		a.refresh = append(a.refresh, in.RefreshToken)
	}
	return a
}

// unverifiedAccount 登录着、邮箱却还没验证过的账号：现在的流程建不出来，以前建的才会这样。
func (e *loginEnv) unverifiedAccount(label string) localAccount {
	e.t.Helper()
	a := e.localAccount(label, 2)
	e.exec("UPDATE users SET email_verified = 0 WHERE id = ?", userid.UserID(a.id))
	return a
}

// signedInAt 把这个人的会话都改成这么久以前认证的。
func (e *loginEnv) signedInAt(accountID string, ago time.Duration) {
	e.t.Helper()
	e.exec("UPDATE user_sessions SET authenticated_at = ? WHERE user_id = ?", time.Now().UTC().Add(-ago), userid.UserID(accountID))
}

func (e *loginEnv) liveSessions(accountID string) int {
	e.t.Helper()
	return e.count("SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND revoked_at IS NULL", userid.UserID(accountID))
}

// works 这张访问令牌现在能不能用。
func (e *loginEnv) works(access string) bool {
	e.t.Helper()
	status, _ := e.call(http.MethodGet, "/me/profile", access, nil)
	return status == http.StatusOK
}
