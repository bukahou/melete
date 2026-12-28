package accountadmin

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/access"
	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/maillog"
	"github.com/bukahou/melete/backend/internal/session"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 往返测试（cmd/melete-api）走不到的几种：身份内核在半路出错。

const (
	boss   = "01900000-0000-7000-8000-000000000001"
	reader = "01900000-0000-7000-8000-000000000002"
)

// fakeWorld 一个管理员、一个用户名 + 密码的账号；各个动作按需要出错。
type fakeWorld struct {
	issueErr, revokeErr error
	// abandoned 建号之后管理员关掉了页面
	abandon  context.CancelFunc
	issuedBy kernel.UserID
	issueCtx error
}

func (w *fakeWorld) CreateAccount(context.Context, localaccount.AdminCreate) (kernel.UserID, error) {
	if w.abandon != nil {
		w.abandon()
	}
	return reader, nil
}

func (w *fakeWorld) IssueSetupCode(ctx context.Context, _ localaccount.SetupRequest) (*localaccount.SetupCode, error) {
	w.issuedBy, w.issueCtx = audit.ActorFrom(ctx), ctx.Err()
	if w.issueErr != nil {
		return nil, w.issueErr
	}
	return &localaccount.SetupCode{Code: "K7QMR4TZXA2WNJ5HDC63YBVPSE", Identifier: "reader", ExpiresAt: time.Now().Add(24 * time.Hour), RevokedSessions: 2}, nil
}

func (w *fakeWorld) Unlock(context.Context, localaccount.Identifier) error { return nil }

func (w *fakeWorld) RevokeSessions(context.Context, kernel.UserID, string) (int, error) {
	return 0, w.revokeErr
}

func (w *fakeWorld) RequireAdmin(_ context.Context, id userid.UserID) error {
	if id != boss {
		return access.ErrNotAdmin
	}
	return nil
}

func (w *fakeWorld) FindUser(_ context.Context, id userid.UserID) (access.User, error) {
	return access.User{ID: id, DisplayName: "Reader", Tier: access.TierBasic, SignIn: access.SignIn{Kind: account.KindLocal, Username: "reader", Active: true}}, nil
}

func (w *fakeWorld) RequireRecent(context.Context, credentials.Caller) error { return nil }
func (w *fakeWorld) CheckNewAccount(context.Context, string, string) error   { return nil }
func (w *fakeWorld) List(context.Context, string) ([]session.Session, error) { return nil, nil }
func (w *fakeWorld) Report(context.Context) (maillog.Report, error)          { return maillog.Report{}, nil }
func (w *fakeWorld) SourceCounters(context.Context, CounterFilter) ([]LoginCounter, error) {
	return nil, nil
}
func (w *fakeWorld) AccountCounters(context.Context, CounterFilter, userid.UserID) ([]LoginCounter, error) {
	return nil, nil
}

type noCounters struct{ localaccount.CounterStore }

func serviceIn(t *testing.T, w *fakeWorld) (*Service, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	s, err := NewService(Config{
		Kernel: w, Users: w, Self: w, Sessions: w, Counters: w, LoginCounters: noCounters{}, Rules: localaccount.DefaultThrottleRules(),
		Mail: w, SiteURL: "https://web.example.test", Log: slog.New(slog.NewJSONHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, &logs
}

// 账号建好了、码没发出来：照样算建成，只是没有码，日志里留着；能再发一次。
func TestCreatedWithoutCodeIsStillCreated(t *testing.T) {
	w := &fakeWorld{issueErr: errors.New("库断了")}
	s, logs := serviceIn(t, w)
	made, err := s.CreateAccount(context.Background(), credentials.Caller{UserID: boss}, NewAccount{Username: "reader"})
	if err != nil || made.SetupCode != nil || made.User.ID != reader {
		t.Errorf("%+v，%v", made, err)
	}
	if !strings.Contains(logs.String(), reader) {
		t.Error("要留一条日志")
	}
	w.issueErr = nil
	again, err := s.IssueSetupCode(context.Background(), credentials.Caller{UserID: boss}, reader, false)
	if err != nil || again.Code != "K7QMR 4TZXA 2WNJ5 HDC63 YBVPSE" || again.SetupURL != "https://web.example.test/auth/setup" {
		t.Errorf("%+v，%v", again, err)
	}
}

// 建号做到一半管理员关掉了页面：码照样发完，记在他名下。
func TestCreationOutlivesTheRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	w := &fakeWorld{abandon: cancel}
	s, _ := serviceIn(t, w)
	made, err := s.CreateAccount(ctx, credentials.Caller{UserID: boss}, NewAccount{Username: "reader"})
	if err != nil || made.SetupCode == nil || w.issueCtx != nil || w.issuedBy != boss {
		t.Errorf("%+v，%v；发码时 ctx %v，操作者 %q", made, err, w.issueCtx, w.issuedBy)
	}
}

// 旧密码作废了、设备没踢干净：码照样给，说得出没踢干净。
func TestIncompleteSignOutIsReported(t *testing.T) {
	s, logs := serviceIn(t, &fakeWorld{revokeErr: errors.New("库断了")})
	out, err := s.IssueSetupCode(context.Background(), credentials.Caller{UserID: boss}, reader, true)
	if err != nil || out.Code == "" || out.SignedOut == nil || out.SignedOut.Complete || out.SignedOut.Devices != 2 {
		t.Errorf("%+v，%v", out, err)
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Error("要有人看：记 ERROR")
	}
}

func TestMergeKeepsTheLatest(t *testing.T) {
	now := time.Now()
	early, late := Lockout{Failures: 12, Until: now}, Lockout{Failures: 10, Until: now.Add(time.Minute)}
	want := Lockout{Failures: 12, Until: now.Add(time.Minute)}
	if got := early.merge(&late); *got != want {
		t.Errorf("%+v", got)
	}
	if got := late.merge(&early); *got != want {
		t.Errorf("%+v", got)
	}
	if got := early.merge(nil); *got != early {
		t.Errorf("%+v", got)
	}
}
