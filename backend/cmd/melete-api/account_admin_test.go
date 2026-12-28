package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/httpapi"
	"github.com/bukahou/melete/backend/internal/mailer/smtptest"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 管理员管用户名 + 密码的账号：全部经对外的接口走。

// adminUser、adminReply 管理接口的回答，用到的字段都在里面。
type adminUser struct {
	ID, DisplayName, Email, Tier, SignInMethod, ProviderName, Username string
	EmailVerified, PasswordSet                                         bool
}

type lockoutReply struct {
	Failures    int
	LockedUntil time.Time
}

type adminReply struct {
	reply
	Items     []adminUser
	User      adminUser
	SetupCode *struct {
		Username, Code, SetupURL string
		ExpiresIn                int
	}
	SignedOut *struct {
		Devices  int
		Complete bool
	}
	ActiveSessions   int
	SetupCodeBlocked string
	Lockout          *lockoutReply
	Accounts         []struct {
		User    adminUser
		Lockout lockoutReply
	}
	Addresses []struct {
		Address string
		Lockout lockoutReply
	}
	UnknownNames   int
	Unlocked       bool
	Configured     bool
	Days           int
	Sent, Failed   int
	LastSentAt     *time.Time
	RecentFailures []struct {
		At            time.Time
		Letter, Cause string
	}
}

func (e *loginEnv) manage(v visitor, method, path string, payload body) adminReply {
	e.t.Helper()
	v.device = "" // 管理接口不收设备凭据
	out := adminReply{reply: e.send(v, method, path, payload)}
	if err := json.Unmarshal([]byte(out.raw), &out); err != nil && out.raw != "" {
		e.t.Fatalf("%s %s：%s：%v", method, path, out.raw, err)
	}
	return out
}

func (e *loginEnv) mustManage(want int, v visitor, method, path string, payload body) adminReply {
	e.t.Helper()
	out := e.manage(v, method, path, payload)
	if out.status != want {
		e.t.Fatalf("%s %s：%d %s，期望 %d", method, path, out.status, out.raw, want)
	}
	return out
}

func (e *loginEnv) makeAdmin(accountID string) {
	e.t.Helper()
	e.exec("INSERT INTO user_permissions (user_id, permission, granted_at) VALUES (?, 'user:manage', UTC_TIMESTAMP())", userid.UserID(accountID))
}

// passwordAdmin 用密码登录着的管理员；googleAdmin 用 Google 登录着的。
func (e *loginEnv) passwordAdmin() (localAccount, visitor) {
	e.t.Helper()
	a := e.localAccount("boss", 1)
	e.makeAdmin(a.id)
	return a, a.devices[0]
}

func (e *loginEnv) googleAdmin() (signedIn, visitor) {
	e.t.Helper()
	in := e.device("gboss")
	e.makeAdmin(in.accountID)
	return in, visitor{source: e.source(200), lang: "zh", access: in.access}
}

// writes 要先确认是本人的四个动作，对 target 做。
func writes(e *loginEnv, targetID string) map[string]body {
	return map[string]body{
		"/admin/users": {"username": e.tag + "-never"},
		"/admin/users/" + targetID + "/setup-code": {},
		"/admin/users/" + targetID + "/unlock":     {},
		"/admin/lockouts/addresses/unlock":         {"address": e.source(0)},
	}
}

func reads(targetID string) []string {
	return []string{"/admin/users/" + targetID, "/admin/lockouts", "/admin/mail"}
}

// 不是管理员的：每一个都是 404，与列表同一种回答，什么都没做；没登录的是 401。
func TestAccountAdminIsHiddenFromOthersIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	target := e.localAccount("target", 0)
	ordinary := e.localAccount("plain", 1)
	plain := ordinary.devices[0]
	e.signedInAt(ordinary.id, time.Hour) // 登录很久了的也一样：⛔ 不能让他从「先确认是本人」看出这里有东西
	want := e.manage(plain, http.MethodGet, "/admin/users", nil)
	if want.status != http.StatusNotFound {
		t.Fatalf("对照：%d %s", want.status, want.raw)
	}
	check := func(method, path string, payload body) {
		t.Helper()
		if got := e.manage(plain, method, path, payload); got.status != http.StatusNotFound || got.raw != want.raw {
			t.Errorf("%s %s：%d %s", method, path, got.status, got.raw)
		}
		if got := e.manage(visitor{}, method, path, payload); got.status != http.StatusUnauthorized {
			t.Errorf("%s %s 没登录：%d %s", method, path, got.status, got.raw)
		}
	}
	for _, path := range reads(target.id) {
		check(http.MethodGet, path, nil)
	}
	for path, payload := range writes(e, target.id) {
		check(http.MethodPost, path, payload)
	}
	if n := e.count("SELECT COUNT(*) FROM users WHERE username = ?", e.tag+"-never"); n != 0 {
		t.Error("不是管理员却建出了账号")
	}
}

// 开关关着：管理用户名 + 密码账号的一律 404，管理员也一样；列表与档位照常（第三方账号用得着）。
func TestAccountAdminSwitchedOffIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	target := e.localAccount("target", 0)
	_, boss := e.passwordAdmin()
	e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/users/"+target.id, nil) // 对照：开着时看得到
	e.deploy(loginOptions{passwordOff: true})
	checked := 0
	for _, path := range reads(target.id) {
		checked++
		if got := e.manage(boss, http.MethodGet, path, nil); got.status != http.StatusNotFound {
			t.Errorf("%s：%d %s", path, got.status, got.raw)
		}
	}
	for path, payload := range writes(e, target.id) {
		for _, who := range []visitor{boss, {}} {
			checked++
			if got := e.manage(who, http.MethodPost, path, payload); got.status != http.StatusNotFound {
				t.Errorf("%s：%d %s", path, got.status, got.raw)
			}
		}
	}
	if checked != 11 || len(httpapi.AccountAdminRoutes()) != 7 {
		t.Errorf("对照：查了 %d 次，清单 %d 条", checked, len(httpapi.AccountAdminRoutes()))
	}
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/users", nil); len(got.Items) == 0 {
		t.Errorf("列表：%s", got.raw)
	}
	e.mustManage(http.StatusNoContent, boss, http.MethodPut, "/admin/users/"+target.id+"/tier", body{"tier": "advanced"})
}

// 登录有一段时间了的管理员，每个动作都先被要求确认是本人，说得出怎么确认；确认之后做得了。只看的不用。
func TestAdminConfirmsBeforeWritingIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	target := e.localAccount("target", 0)
	admin, boss := e.passwordAdmin()
	google, googleBoss := e.googleAdmin()
	for _, c := range []struct {
		who, id, method string
		v               visitor
	}{{"用密码登录的", admin.id, "password", boss}, {"用 Google 登录的", google.accountID, "third_party", googleBoss}} {
		for _, ago := range []time.Duration{11 * time.Minute, 0} {
			if ago == 0 { // 加这一列之前就有的登录：不知道什么时候认证的，也要先确认
				e.exec("UPDATE user_sessions SET authenticated_at = NULL WHERE user_id = ?", userid.UserID(c.id))
			} else {
				e.signedInAt(c.id, ago)
			}
			for path, payload := range writes(e, target.id) {
				got := e.manage(c.v, http.MethodPost, path, payload)
				if got.status != http.StatusForbidden || got.Reason != "reauth_required" || got.ReauthMethod != c.method {
					t.Errorf("%s，%s：%d %s", c.who, path, got.status, got.raw)
				}
			}
		}
		for _, path := range reads(target.id) {
			e.mustManage(http.StatusOK, c.v, http.MethodGet, path, nil)
		}
	}
	if n := e.count("SELECT COUNT(*) FROM users WHERE username = ?", e.tag+"-never"); n != 0 {
		t.Error("没确认本人就建出了账号")
	}

	confirmed := e.mustPost(http.StatusOK, boss, "/auth/reauth", body{"password": goodPassword})
	boss.access = confirmed.Session.AccessToken
	e.mustManage(http.StatusOK, boss, http.MethodPost, "/admin/users/"+target.id+"/setup-code", nil)
	// 用 Google 登录的：再走一次，换上新的登录
	again := e.redeem(e.browser().signIn(e.google, e.person("gboss"), "/admin"))
	if again.accountID != google.accountID {
		t.Fatal("对照：再走一次要回到同一个账号")
	}
	googleBoss.access = again.access
	e.mustManage(http.StatusOK, googleBoss, http.MethodPost, "/admin/users/"+target.id+"/setup-code", nil)
}

// 建号 → 本人凭码设密码 → 登录。码只在回答里，日志里没有；重新发之后旧码作废。
func TestAdminCreatesAccountIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{registration: "admin_only"})
	admin, boss := e.passwordAdmin()
	name := e.tag + "-made"
	made := e.mustManage(http.StatusCreated, boss, http.MethodPost, "/admin/users", body{"username": " " + name + " ", "name": "小明"})
	if made.User.Username != name || made.User.DisplayName != "小明" || made.User.SignInMethod != "password" || made.User.PasswordSet || made.User.Tier != "basic" {
		t.Errorf("%s", made.raw)
	}
	code := made.SetupCode
	if code == nil || code.Username != name || code.SetupURL != webOrigin+"/auth/setup" || code.ExpiresIn < 86000 || code.ExpiresIn > 86400 {
		t.Fatalf("%s", made.raw)
	}
	if groups := strings.Split(code.Code, " "); len(groups) != 5 || len(groups[0]) != 5 {
		t.Errorf("设定码要五个字一组：%d 组", len(groups))
	}
	v := e.visitor(0)
	e.refused(http.StatusUnauthorized, "invalid_credentials", v, "/auth/password", body{"username": name, "password": goodPassword})
	again := e.mustManage(http.StatusOK, boss, http.MethodPost, "/admin/users/"+made.User.ID+"/setup-code", nil)
	if again.SetupCode == nil || again.SignedOut != nil {
		t.Fatalf("%s", again.raw)
	}
	e.refused(http.StatusBadRequest, "invalid_code", v, "/auth/setup-password", body{"identifier": name, "code": code.Code, "newPassword": goodPassword})
	done := e.mustPost(http.StatusOK, v, "/auth/setup-password", body{"identifier": again.SetupCode.Username, "code": again.SetupCode.Code, "newPassword": goodPassword})
	if done.Session == nil || done.Session.Display != "小明" {
		t.Fatalf("%s", done.raw)
	}
	e.verified(done.in())
	e.mustLogIn(v.source, name, goodPassword, "")
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/users/"+made.User.ID, nil); !got.User.PasswordSet || got.ActiveSessions != 2 || got.SetupCodeBlocked != "" {
		t.Errorf("%s", got.raw)
	}

	logs := e.logs.String()
	for _, secret := range []string{code.Code, strings.ReplaceAll(code.Code, " ", ""), again.SetupCode.Code, strings.ReplaceAll(again.SetupCode.Code, " ", "")} {
		if strings.Contains(logs, secret) {
			t.Error("日志里有设定码")
		}
	}
	for _, event := range []string{"account.created_by_admin", "setup_code.issued"} {
		line := lineWith(logs, event)
		if !strings.Contains(line, `"actor":"`+admin.id+`"`) || !strings.Contains(line, made.User.ID) {
			t.Errorf("日志里要有是谁对谁做的：%s", line)
		}
	}
}

// lineWith 日志里第一条带着 event 的；没有是空串。
func lineWith(logs, event string) string {
	for line := range strings.Lines(logs) {
		if strings.Contains(line, `"event":"`+event+`"`) {
			return line
		}
	}
	return ""
}

// 建号时哪里不对说得清；第三方账号占着的用户名也算有人用。
func TestAdminCreateRefusalsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{registration: "admin_only"})
	_, boss := e.passwordAdmin()
	e.device("taken") // 第三方账号，用户名是 <标记>-taken
	owner := e.localAccount("owner", 0)
	for label, c := range map[string]struct {
		status  int
		reason  string
		payload body
	}{
		"第三方账号的用户名": {409, "username_taken", body{"username": e.tag + "-TAKEN"}},
		"密码账号的用户名":  {409, "username_taken", body{"username": owner.username}},
		"别人验证过的邮箱":  {409, "email_taken", body{"username": e.tag + "-a", "email": owner.email, "emailVerified": true}},
		"用户名里有空格":   {400, "invalid_username", body{"username": "a b c"}},
		"用户名是全角的":   {400, "invalid_username", body{"username": "ａｂｃｄ"}}, // 内核会悄悄换成半角，而换完的没有查过重
		"用户名是空的":    {400, "invalid_username", body{"username": ""}},
		"用户名太短":     {400, "invalid_username", body{"username": "ab"}},
		"邮箱不对":      {400, "invalid_email", body{"username": e.tag + "-b", "email": "nobody"}},
		"名字里有换行":    {400, "invalid_request", body{"username": e.tag + "-c", "name": "a\nb"}},
	} {
		if got := e.manage(boss, http.MethodPost, "/admin/users", c.payload); got.status != c.status || got.Reason != c.reason {
			t.Errorf("%s：%d %s", label, got.status, got.raw)
		}
	}
	before := e.accounts()
	e.deploy(loginOptions{registration: "closed"})
	if got := e.manage(boss, http.MethodPost, "/admin/users", body{"username": e.tag + "-d"}); got.status != 403 || got.Reason != "method_not_allowed" || !strings.Contains(got.Message, "不许新建") {
		t.Errorf("不许建号的环境：%d %s", got.status, got.raw)
	}
	if e.accounts() != before {
		t.Error("没建成却多了账号")
	}
}

// 邮箱：确认过是本人的能用来登录；没确认过的不能，也不占着那个地址。
func TestAdminCreatedEmailIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	_, boss := e.passwordAdmin()
	setUp := func(label string, verified bool) adminUser {
		t.Helper()
		made := e.mustManage(http.StatusCreated, boss, http.MethodPost, "/admin/users",
			body{"username": e.tag + "-" + label, "email": e.address("shared"), "emailVerified": verified})
		if made.User.EmailVerified != verified || made.User.Email != e.address("shared") || made.User.DisplayName != e.tag+"-"+label {
			t.Errorf("%s", made.raw)
		}
		e.mustPost(http.StatusOK, e.visitor(0), "/auth/setup-password", body{"identifier": made.SetupCode.Username, "code": made.SetupCode.Code, "newPassword": goodPassword + label})
		return made.User
	}
	setUp("unsure", false)
	e.refused(http.StatusUnauthorized, "invalid_credentials", e.visitor(0), "/auth/password", body{"username": e.address("shared"), "password": goodPassword + "unsure"})
	sure := setUp("sure", true)
	if in := e.mustLogIn(e.source(0), e.address("shared"), goodPassword+"sure", ""); in.AccountID != sure.ID {
		t.Error("用邮箱登录登进了别的账号")
	}
}

// 重置的两种：不怀疑时旧密码与登着的设备照旧，直到设好新的；怀疑时当场作废、全部退出。
func TestAdminResetsPasswordIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	_, boss := e.passwordAdmin()
	target := e.localAccount("target", 2)
	path := "/admin/users/" + target.id
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, path, nil); got.ActiveSessions != 2 || !got.User.PasswordSet || got.User.Email != target.email || !got.User.EmailVerified {
		t.Errorf("%s", got.raw)
	}
	plain := e.mustManage(http.StatusOK, boss, http.MethodPost, path+"/setup-code", body{"suspectedCompromise": false})
	e.nextLetter(target.email, "管理员发起了密码重置")
	if plain.SignedOut != nil || !e.works(target.devices[0].access) {
		t.Errorf("没选怀疑，设备不该退出：%s", plain.raw)
	}
	e.mustLogIn(e.source(0), target.username, goodPassword, "")

	suspected := e.mustManage(http.StatusOK, boss, http.MethodPost, path+"/setup-code", body{"suspectedCompromise": true})
	e.nextLetter(target.email, "管理员发起了密码重置")
	if suspected.SignedOut == nil || suspected.SignedOut.Devices != 3 || !suspected.SignedOut.Complete {
		t.Errorf("%s", suspected.raw)
	}
	for i, device := range target.devices {
		if e.works(device.access) {
			t.Errorf("第 %d 台还能用", i)
		}
		e.mustNotRenew("怀疑被盗之后", target.refresh[i])
	}
	e.refused(http.StatusUnauthorized, "invalid_credentials", e.visitor(0), "/auth/password", body{"username": target.username, "password": goodPassword})
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, path, nil); got.User.PasswordSet || got.ActiveSessions != 0 {
		t.Errorf("%s", got.raw)
	}
	e.refused(http.StatusBadRequest, "invalid_code", e.visitor(0), "/auth/setup-password", body{"identifier": target.username, "code": plain.SetupCode.Code, "newPassword": newPassword})
	e.mustPost(http.StatusOK, e.visitor(0), "/auth/setup-password", body{"identifier": target.username, "code": suspected.SetupCode.Code, "newPassword": newPassword})
}

// 拿到设定码就能变成那个人：自己、别的管理员、第三方账号、停用的账号都发不了，说得出为什么，库里也没留下码。
func TestSetupCodeOnlyForOrdinaryAccountsIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	admin, boss := e.passwordAdmin()
	other := e.localAccount("other", 0)
	e.makeAdmin(other.id)
	super := e.localAccount("super", 0)
	e.exec("INSERT INTO user_permissions (user_id, permission, granted_at) VALUES (?, '*', UTC_TIMESTAMP())", userid.UserID(super.id))
	google := e.device("someone")
	stopped := e.localAccount("stopped", 0)
	e.exec("UPDATE users SET status = 3 WHERE id = ?", userid.UserID(stopped.id))
	for id, want := range map[string]struct{ blocked, reason string }{
		admin.id: {"self", "method_not_allowed"}, other.id: {"admin", "method_not_allowed"}, super.id: {"admin", "method_not_allowed"},
		google.accountID: {"third_party", "method_not_allowed"}, stopped.id: {"disabled", "account_disabled"},
	} {
		path := "/admin/users/" + id
		if got := e.mustManage(http.StatusOK, boss, http.MethodGet, path, nil); got.SetupCodeBlocked != want.blocked {
			t.Errorf("%s：%s", want.blocked, got.raw)
		}
		for _, suspected := range []bool{false, true} {
			if got := e.manage(boss, http.MethodPost, path+"/setup-code", body{"suspectedCompromise": suspected}); got.status != http.StatusForbidden || got.Reason != want.reason {
				t.Errorf("%s：%d %s", want.blocked, got.status, got.raw)
			}
		}
		if n := e.count("SELECT COUNT(*) FROM idp_local_codes WHERE subject = ?", id); n != 0 {
			t.Errorf("%s：库里留下了设定码", want.blocked)
		}
	}
	e.verified(google) // 登着的没有被踢掉
	for _, missing := range []string{"00000000-0000-0000-0000-000000000000", "not-an-id"} {
		for _, action := range []string{"/setup-code", "/unlock"} {
			if got := e.manage(boss, http.MethodPost, "/admin/users/"+missing+action, nil); got.status != http.StatusNotFound {
				t.Errorf("没有这个人：%d %s", got.status, got.raw)
			}
		}
	}
}

// 界面与接口都给不了别人管理员权限，也动不了管理员的档位。
func TestNobodyCanGrantAdminIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	admin, boss := e.passwordAdmin()
	target := e.localAccount("target", 0)
	permissions := func() int {
		return e.count("SELECT COUNT(*) FROM user_permissions WHERE user_id IN (?, ?)", userid.UserID(target.id), userid.UserID(admin.id))
	}
	for _, tier := range []string{"admin", "user:manage", "*", ""} {
		if got := e.manage(boss, http.MethodPut, "/admin/users/"+target.id+"/tier", body{"tier": tier}); got.status != http.StatusNotFound || permissions() != 1 {
			t.Errorf("%q：%d %s", tier, got.status, got.raw)
		}
	}
	if got := e.manage(boss, http.MethodPut, "/admin/users/"+admin.id+"/tier", body{"tier": "basic"}); got.status != http.StatusConflict {
		t.Errorf("改管理员的档位：%d %s", got.status, got.raw)
	}
	e.mustManage(http.StatusNoContent, boss, http.MethodPut, "/admin/users/"+target.id+"/tier", body{"tier": "advanced"}) // 对照
}

// 真的锁一次：看得到是谁、到什么时候；误填进用户名的口令看不到，只有个数；解开之后马上登得进。
func TestLockedAccountIsListedAndUnlockedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	admin, boss := e.passwordAdmin()
	target := e.localAccount("target", 0)
	before := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/lockouts", nil)
	mistyped := e.tag + "-Pa55word!typed"
	e.failUntilLocked(e.source(1), strings.ToUpper(target.username)) // 换着大小写、用邮箱试的，都算在他头上
	e.failUntilLocked(e.source(2), target.email)
	e.failUntilLocked(e.source(3), mistyped)

	got := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/lockouts", nil)
	var mine []lockoutReply
	for _, a := range got.Accounts {
		if a.User.ID == target.id {
			mine = append(mine, a.Lockout)
			if a.User.Username != target.username || a.User.DisplayName != "显示名-target" {
				t.Errorf("%+v", a.User)
			}
		}
	}
	if len(mine) != 1 || mine[0].Failures < 10 || time.Until(mine[0].LockedUntil) < time.Minute || time.Until(mine[0].LockedUntil) > time.Hour {
		t.Fatalf("同一个人只列一条，说得出到什么时候：%+v", mine)
	}
	if got.UnknownNames != before.UnknownNames+1 || strings.Contains(strings.ToLower(got.raw), "pa55word") {
		t.Errorf("误填的口令只给个数（之前 %d，现在 %d）", before.UnknownNames, got.UnknownNames)
	}
	detail := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/users/"+target.id, nil)
	if detail.Lockout == nil || !detail.Lockout.LockedUntil.Equal(mine[0].LockedUntil) {
		t.Errorf("%s", detail.raw)
	}

	e.refused(http.StatusTooManyRequests, "throttled", e.visitor(9), "/auth/password", body{"username": target.username, "password": goodPassword})
	if out := e.mustManage(http.StatusOK, boss, http.MethodPost, "/admin/users/"+target.id+"/unlock", nil); !out.Unlocked {
		t.Errorf("%s", out.raw)
	}
	for _, name := range []string{target.username, strings.ToUpper(target.username), target.email} {
		e.mustLogIn(e.source(9), name, goodPassword, "")
	}
	if after := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/users/"+target.id, nil); after.Lockout != nil {
		t.Errorf("解开之后：%s", after.raw)
	}
	if out := e.mustManage(http.StatusOK, boss, http.MethodPost, "/admin/users/"+target.id+"/unlock", nil); out.Unlocked {
		t.Error("本来就没锁着，要说得出来")
	}
	logs := e.logs.String()
	if line := lineWith(logs, "account.unlocked"); !strings.Contains(line, `"actor":"`+admin.id+`"`) || !strings.Contains(line, target.id) {
		t.Errorf("日志里要有是谁解开了谁：%s", line)
	}
	if strings.Contains(strings.ToLower(logs), "pa55word") {
		t.Error("误填的口令进了日志")
	}
}

// 来源被锁：看得到，解得开。
func TestLockedSourceIsListedAndUnlockedIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{password: freeQuota()})
	admin, boss := e.passwordAdmin()
	target := e.localAccount("target", 0)
	source := e.source(5)
	for i := range 60 {
		if e.passwordLogin(source, e.tag+"-nobody"+strings.Repeat("x", i), "wrong-password", "").status == http.StatusTooManyRequests {
			break
		}
	}
	listed := func() string {
		for _, a := range e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/lockouts", nil).Addresses {
			if strings.HasPrefix(a.Address, e.network()) {
				if a.Lockout.Failures < 50 || time.Until(a.Lockout.LockedUntil) <= 0 {
					t.Errorf("%+v", a)
				}
				return a.Address
			}
		}
		return ""
	}
	address := listed()
	if address == "" {
		t.Fatal("锁着的来源没有列出来")
	}
	e.refused(http.StatusTooManyRequests, "throttled", e.visitor(5), "/auth/password", body{"username": target.username, "password": goodPassword})
	if out := e.mustManage(http.StatusOK, boss, http.MethodPost, "/admin/lockouts/addresses/unlock", body{"address": address}); !out.Unlocked {
		t.Errorf("%s", out.raw)
	}
	e.mustLogIn(source, target.username, goodPassword, "")
	if listed() != "" {
		t.Error("解开之后还列着")
	}
	for _, other := range []string{address, "not an address", ""} {
		if out := e.mustManage(http.StatusOK, boss, http.MethodPost, "/admin/lockouts/addresses/unlock", body{"address": other}); out.Unlocked {
			t.Errorf("%q 没锁着，要说得出来", other)
		}
	}
	if line := lineWith(e.logs.String(), "account.unlocked"); !strings.Contains(line, `"actor":"`+admin.id+`"`) || !strings.Contains(line, address) {
		t.Errorf("日志里要有是谁解开了哪里：%s", line)
	}
}

// 列表写明各用什么登录。
func TestAdminListSaysHowPeopleSignInIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	admin, boss := e.passwordAdmin()
	google := e.device("someone")
	made := e.mustManage(http.StatusCreated, boss, http.MethodPost, "/admin/users", body{"username": e.tag + "-made"}).User
	viaAkasha := e.browserLogin(e.akasha, "via-akasha")
	found := map[string]adminUser{}
	for _, u := range e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/users?pageSize=100", nil).Items {
		found[u.ID] = u
	}
	for id, want := range map[string]adminUser{
		admin.id: {ID: admin.id, DisplayName: "显示名-boss", Email: admin.email, Tier: "admin", SignInMethod: "password", Username: admin.username, EmailVerified: true, PasswordSet: true},
		made.ID:  {ID: made.ID, DisplayName: e.tag + "-made", Tier: "basic", SignInMethod: "password", Username: e.tag + "-made"},
		google.accountID: {ID: google.accountID, DisplayName: e.tag + "-someone", Email: "mail-" + e.tag + "-someone@example.test", Tier: "basic",
			SignInMethod: "third_party", ProviderName: "Google"},
		// 经登录中转来的：⛔ 不把内部的名字给出去
		viaAkasha: {ID: viaAkasha, DisplayName: e.tag + "-via-akasha", Email: "mail-" + e.tag + "-via-akasha@example.test", Tier: "basic", SignInMethod: "third_party"},
	} {
		if found[id] != want {
			t.Errorf("得到 %+v\n期望 %+v", found[id], want)
		}
	}
}

// 寄信成没成各记一行，没有收件地址；报告看得到。
func TestMailReportIntegration(t *testing.T) {
	e := newLoginEnv(t, loginOptions{})
	_, boss := e.passwordAdmin()
	a := e.localAccount("owner", 0)
	before := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/mail", nil)
	if !before.Configured || before.Days != 7 {
		t.Errorf("%s", before.raw)
	}
	e.askRecovery(e.visitor(0), a.email)
	e.later(2 * time.Minute)
	e.mail.Break(smtptest.RefuseRcpt)
	e.mustPost(http.StatusNoContent, visitor{source: e.source(0), lang: "ja"}, "/auth/recovery/code", body{"email": a.email})
	e.app.settle(e.log)
	got := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/mail", nil)
	if got.Sent != before.Sent+1 || got.Failed != before.Failed+1 || got.LastSentAt == nil || time.Since(*got.LastSentAt) > time.Minute {
		t.Errorf("之前 %s\n现在 %s", before.raw, got.raw)
	}
	if len(got.RecentFailures) == 0 || got.RecentFailures[0].Letter != "code:recover_password" || got.RecentFailures[0].Cause != "refused" {
		t.Errorf("%s", got.raw)
	}
	if strings.Contains(got.raw, a.email) || strings.Contains(got.raw, "@") {
		t.Error("报告里有地址")
	}
	var columns []string
	if err := e.db.Select(&columns, "SELECT column_name FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'mail_deliveries' ORDER BY ordinal_position"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(columns, " ") != "id sent_at letter locale failure" {
		t.Errorf("表里有 %v", columns)
	}
	e.deploy(loginOptions{mailOff: true})
	if got := e.mustManage(http.StatusOK, boss, http.MethodGet, "/admin/mail", nil); got.Configured || got.Sent != 0 {
		t.Errorf("没配发信：%s", got.raw)
	}
}
