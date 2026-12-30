package credentials

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/memstore"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/auth"
)

// oneAccount 只装得下一个账号的用户表，能在建好账号之后的某一步出错。
type oneAccount struct {
	localaccount.IdentifierStore
	created              localaccount.NewLocalUser
	record               localaccount.PasswordRecord
	failSaving, failRead bool
	mailed               chan messages.Message
}

var errDown = errors.New("库断了")

func (o *oneAccount) CreateLocalUser(_ context.Context, u localaccount.NewLocalUser) (kernel.UserID, error) {
	o.created = u
	return "u1", nil
}

func (o *oneAccount) GetLocalUser(context.Context, kernel.UserID) (*kernel.User, error) {
	if o.failRead {
		return nil, errDown
	}
	return &kernel.User{ID: "u1", Username: o.created.Username, Enabled: true}, nil
}

func (o *oneAccount) FindByIdentifier(context.Context, localaccount.Identifier) (localaccount.IdentifierOwner, bool, error) {
	return localaccount.IdentifierOwner{}, false, nil
}

func (o *oneAccount) ListIdentifiers(context.Context, kernel.UserID) ([]localaccount.IdentifierInfo, error) {
	return nil, nil
}

func (o *oneAccount) LoadPassword(context.Context, kernel.UserID) (localaccount.PasswordRecord, error) {
	return o.record, nil
}

func (o *oneAccount) SavePassword(_ context.Context, _ kernel.UserID, _ string, rec localaccount.PasswordRecord) (bool, error) {
	if o.failSaving {
		return false, errDown
	}
	o.record = rec
	return true, nil
}

func (o *oneAccount) UpgradePasswordHash(context.Context, kernel.UserID, string, string) (bool, error) {
	return false, nil
}
func (o *oneAccount) RemovePassword(context.Context, kernel.UserID) error { return nil }
func (o *oneAccount) EmailOnFile(context.Context, string) (bool, error)   { return false, nil }
func (o *oneAccount) SendMessage(_ context.Context, m messages.Message) error {
	o.mailed <- m
	return nil
}

type signIns struct {
	SignIns
	err error
}

func (s signIns) SignInAfter(context.Context, *localaccount.Step, *account.CheckedPassword, string, string) (*auth.Pair, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &auth.Pair{AccountID: "u1"}, nil
}

// register 走一遍注册的两步。
func register(t *testing.T, o *oneAccount, in signIns) (PasswordSet, error) {
	t.Helper()
	o.mailed = make(chan messages.Message, 1)
	counters := memstore.NewCounters()
	accounts, err := localaccount.NewAccounts(localaccount.Config{
		Users: o, Identifiers: o, Creator: o, Passwords: o, Messages: o, LoginCounters: counters, Codes: memstore.NewCodes(),
		Policy: localaccount.Policy{Identifiers: []localaccount.IdentifierKind{localaccount.IdentifierEmail}, Registration: localaccount.RegistrationOpen},
		Keys:   localaccount.KeyRing{Codes: localaccount.KeySet{Current: []byte(strings.Repeat("k", 32))}},
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewService(Config{Kernel: accounts, Local: o, Accounts: account.NewMySQLRepository(nil), SignIns: in, MailAvailable: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.SendRegistrationCode(ctx, "someone", "a@example.test"); err != nil {
		t.Fatal(err)
	}
	code := regexp.MustCompile(`\d{6}`).FindString((<-o.mailed).Code)
	return s.Register(ctx, Registration{Name: "someone", Email: "a@example.test", Code: code, Password: "correct-horse-battery"})
}

// 账号建好之后才出的错：密码已经写进去的算做成了、只差登录，⛔ 不说失败（验证码用掉了，再交一次只会说验证码不对）；
// 密码没写进去的如实报错。
func TestRegisterWhenALaterStepFails(t *testing.T) {
	if done, err := register(t, &oneAccount{}, signIns{}); err != nil || done.Session == nil {
		t.Fatalf("对照：都正常时登录好了：%+v %v", done, err)
	}
	if done, err := register(t, &oneAccount{}, signIns{err: errDown}); err != nil || done.Session != nil {
		t.Errorf("只是没登录上：%+v %v", done, err)
	}
	if done, err := register(t, &oneAccount{failRead: true}, signIns{}); err != nil || done.Session != nil {
		t.Errorf("密码写好了、读回失败：%+v %v", done, err)
	}
	if _, err := register(t, &oneAccount{failSaving: true}, signIns{}); localaccount.CodeOf(err) != localaccount.CodeLookupUnavailable {
		t.Errorf("密码没写进去：%v", err)
	}
}

func TestNewServiceNeedsEverything(t *testing.T) {
	if _, err := NewService(Config{}); err == nil {
		t.Error("什么都没给也构造成功了")
	}
}
