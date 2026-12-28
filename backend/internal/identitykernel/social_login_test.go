package identitykernel

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/federation"

	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/loginreturn"
)

// stubSessions 代替会话服务：记下收到的参数，按预设回答。
type stubSessions struct {
	pair      *auth.Pair
	err       error
	accountID string
	from      auth.SignInFrom
}

func (s *stubSessions) StartSession(_ context.Context, accountID string, from auth.SignInFrom) (*auth.Pair, error) {
	s.accountID, s.from = accountID, from
	return s.pair, s.err
}

func validConfig() SocialConfig {
	return SocialConfig{
		PublicURL: "https://api.example.test", Mount: "/api/v1/auth", WebOrigin: "https://web.example.test",
		RootSecret: strings.Repeat("x", 32), Upstream: GoogleUpstream("client-id", "client-secret"),
	}
}

func discardLog() *slog.Logger { return slog.New(slog.DiscardHandler) }

func newTestLogin(t *testing.T, sessions SessionStarter, log *slog.Logger) *SocialLogin {
	t.Helper()
	s, err := NewSocialLogin(validConfig(), kernel.NewMemoryStore(), sessions, log)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewSocialLoginRejectsBrokenConfig(t *testing.T) {
	newTestLogin(t, &stubSessions{}, discardLog())
	for label, breakIt := range map[string]func(*SocialConfig){
		"没有接口地址":  func(c *SocialConfig) { c.PublicURL = "" },
		"接口地址带路径": func(c *SocialConfig) { c.PublicURL += "/api/v1" },
		"没有网页地址":  func(c *SocialConfig) { c.WebOrigin = "" },
		"根密钥太短":   func(c *SocialConfig) { c.RootSecret = c.RootSecret[:31] },
		"没有客户端密钥": func(c *SocialConfig) { c.Upstream = GoogleUpstream("client-id", "") },
	} {
		cfg := validConfig()
		breakIt(&cfg)
		if _, err := NewSocialLogin(cfg, kernel.NewMemoryStore(), &stubSessions{}, discardLog()); err == nil {
			t.Errorf("%s：装配成功了", label)
		}
	}
}

// 在上游登记的回调地址由这几样拼出来，要逐字一致；这里把它钉住。
func TestCallbackAddressIsWhatWeRegister(t *testing.T) {
	publicURL, err := PublicURLOf("https://api.example.test/api/v1", "/api/v1")
	if err != nil {
		t.Fatal(err)
	}
	const registered = "https://api.example.test/api/v1/auth/federation/google/callback"
	if got, err := federation.CallbackURLAt(publicURL, "/api/v1/auth", upstreamName); err != nil || got != registered {
		t.Errorf("库算出的回调地址是 %s（%v），期望 %s", got, err, registered)
	}
	if "https://api.example.test/api/v1/auth"+CallbackPath != registered {
		t.Errorf("CallbackPath = %s，与库挂载的地址对不上", CallbackPath)
	}
	if google := GoogleUpstream("id", "secret"); google.Name != upstreamName || google.IssuerURL != federation.GoogleIssuer || google.Prompt != "select_account" {
		t.Errorf("Google 上游：名字 %q，issuer %q，prompt %q", google.Name, google.IssuerURL, google.Prompt)
	}
}

func TestPublicURLOf(t *testing.T) {
	for base, want := range map[string]string{
		"https://api.example.test/api/v1":      "https://api.example.test",
		"https://api.example.test/api/v1/":     "https://api.example.test",
		"http://localhost:8899/api/v1":         "http://localhost:8899",
		"https://api.example.test":             "",
		"https://api.example.test/":            "",
		"https://api.example.test/api/v2":      "",
		"https://api.example.test/x/api/v1":    "",
		"https://api.example.test/api/v1/auth": "",
		"https://api.example.test/api/v1?x=1":  "",
		"https://api.example.test/api/v1#x":    "",
		"https://user@api.example.test/api/v1": "",
		"ftp://api.example.test/api/v1":        "",
		"api.example.test/api/v1":              "",
		"/api/v1":                              "",
		"https://api.example.test/api%2Fv1":    "",
	} {
		got, err := PublicURLOf(base, "/api/v1")
		if got != want || (err == nil) != (want != "") {
			t.Errorf("PublicURLOf(%q) = (%q, %v)，期望 %q", base, got, err, want)
		}
	}
}

// 内核的每一种失败原因都要对上一个客户端认识的；没见过的按「本站出错」。
func TestReasonOf(t *testing.T) {
	for kernelReason, want := range map[string]loginreturn.Reason{
		federation.ReasonCancelled:   loginreturn.ReasonCancelled,
		federation.ReasonState:       loginreturn.ReasonState,
		federation.ReasonUpstream:    loginreturn.ReasonUpstream,
		federation.ReasonUnavailable: loginreturn.ReasonUpstream,
		federation.ReasonBanned:      loginreturn.ReasonBanned,
		federation.ReasonInternal:    loginreturn.ReasonApplication,
		"something-new":              loginreturn.ReasonApplication,
	} {
		if got := reasonOf(kernelReason); got != want {
			t.Errorf("%s → %s，期望 %s", kernelReason, got, want)
		}
	}
}

// 用户名取自显示名；名字这次没取到时先不建号，上游就是没给名字的用兜底。
func TestUsernameOf(t *testing.T) {
	free := func(string) (bool, error) { return false, nil }
	ctx := context.Background()
	if got, err := usernameOf(ctx, kernel.UpstreamIdentity{Provider: "google", Name: "Ada L", Email: "secret.mail@example.test"}, free); err != nil || got != "AdaL" {
		t.Errorf("(%q, %v)，期望 AdaL —— ⛔ 不取邮箱", got, err)
	}
	if got, err := usernameOf(ctx, kernel.UpstreamIdentity{Provider: "google", Email: "secret.mail@example.test"}, free); err != nil || got != "google_user" {
		t.Errorf("没有名字：(%q, %v)，期望 google_user", got, err)
	}
	if _, err := usernameOf(ctx, kernel.UpstreamIdentity{Provider: "google", ProfileIncomplete: true}, free); !errors.Is(err, kernel.ErrProfileUnavailable) {
		t.Errorf("名字没取到：%v，期望 ErrProfileUnavailable", err)
	}
}

// 核对都过了、建会话那一步的几种结果：账号恰好被停用、本站出错、用户关掉了页面。
func TestAfterSignIn(t *testing.T) {
	signedInAt := time.Unix(1_700_000_000, 0)
	signedIn := federation.UpstreamSignIn{User: &kernel.User{ID: "acct-1", Enabled: true}, Upstream: upstreamName, At: signedInAt, Next: "melete://auth/callback"}
	ok := &auth.Pair{AccessToken: "acc", RefreshToken: "ref", ExpiresIn: 900}
	for label, tc := range map[string]struct {
		sessions  stubSessions
		cancelled bool
		want      string
		wantLevel string // 空 = 不该有日志
	}{
		"登录成功":    {stubSessions{pair: ok}, false, "melete://auth/callback#access_token=acc&expires_in=900&refresh_token=ref", ""},
		"账号恰好被停用": {stubSessions{err: auth.ErrAccountUnavailable}, false, "melete://auth/callback?oidc_error=banned", ""},
		"本站出错":    {stubSessions{err: errors.New("库坏了")}, false, "melete://auth/callback?oidc_error=application", "ERROR"},
		"用户关掉了页面": {stubSessions{err: context.Canceled}, true, "melete://auth/callback?oidc_error=application", "INFO"},
	} {
		var logs bytes.Buffer
		s := newTestLogin(t, &tc.sessions, slog.New(slog.NewTextHandler(&logs, nil)))
		ctx, cancel := context.WithCancel(context.Background())
		if tc.cancelled {
			cancel()
		}
		w := httptest.NewRecorder()
		s.afterSignIn(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil), signedIn)
		cancel()
		if got := w.Header().Get("Location"); w.Code != http.StatusFound || got != tc.want {
			t.Errorf("%s：%d %s，期望 %s", label, w.Code, got, tc.want)
		}
		if from := tc.sessions.from; tc.sessions.accountID != "acct-1" || from.DeviceInfo != "oidc/ios" || from.Upstream != "google" || !from.AuthenticatedAt.Equal(signedInAt) {
			t.Errorf("%s：给账号 %q 建会话，来历 %+v", label, tc.sessions.accountID, from)
		}
		if (tc.wantLevel == "") != (logs.Len() == 0) || !strings.Contains(logs.String(), tc.wantLevel) {
			t.Errorf("%s：日志 %q，期望级别 %q", label, logs.String(), tc.wantLevel)
		}
	}
}

// 不认识的上游名、出发时本站出错：都送去登录页，不让人停在一张报错页上。
func TestFailurePagesLeadToTheLoginPage(t *testing.T) {
	s := newTestLogin(t, &stubSessions{}, discardLog())
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/federation/unknown/start", nil))
	if got := w.Header().Get("Location"); got != "https://web.example.test/auth/login?oidc_error=state" {
		t.Errorf("不认识的上游名：%d %s", w.Code, got)
	}
	w = httptest.NewRecorder()
	failurePages{s}.ServerError(w, httptest.NewRequest(http.MethodGet, "/", nil), "")
	if got := w.Header().Get("Location"); got != "https://web.example.test/auth/login?oidc_error=application" {
		t.Errorf("出发时出错：%d %s", w.Code, got)
	}
}
