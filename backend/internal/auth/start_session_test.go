package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/melete/backend/internal/account"
)

const testAccountID = "01936d4e-0000-7000-8000-000000000001"

// oneAccount 只认识一个账号；found 为 nil 就是没有这个人。
type oneAccount struct {
	account.Repository
	found   *account.Account
	err     error
	touched int
}

func (r *oneAccount) FindByID(context.Context, string) (*account.Account, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.found == nil {
		return nil, account.ErrNotFound
	}
	return r.found, nil
}

func (r *oneAccount) TouchLogin(context.Context, string) error { r.touched++; return nil }

// 身份核对过之后、令牌签出之前，账号要再现读一次：恰好被停用或删掉的人拿不到令牌，也不留下会话。
func TestStartSession(t *testing.T) {
	broken := errors.New("库坏了")
	for label, tc := range map[string]struct {
		accounts oneAccount
		wantErr  error
		sessions int
	}{
		"正常":     {oneAccount{found: &account.Account{ID: testAccountID, Status: account.StatusActive}}, nil, 1},
		"停用":     {oneAccount{found: &account.Account{ID: testAccountID, Status: account.StatusBanned}}, ErrAccountUnavailable, 0},
		"没有这个人":  {oneAccount{}, ErrAccountUnavailable, 0},
		"账号读不出来": {oneAccount{err: broken}, broken, -1}, // 会话留没留都行：续期时还会再查一次账号
	} {
		t.Run(label, func(t *testing.T) {
			sessions, err := localauth.NewSessionGuard(localauth.NewSessionMemStore(),
				func(context.Context, string) (localauth.AccountStatus, error) {
					return localauth.AccountStatus{Active: true}, nil
				}, RefreshTTL)
			if err != nil {
				t.Fatal(err)
			}
			s := NewService(nil, sessions, &tc.accounts, nil, "test-secret", nil)
			pair, err := s.StartSession(context.Background(), testAccountID, "oidc/web", "")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("得到 %v，期望 %v", err, tc.wantErr)
			}
			if (pair != nil) != (tc.wantErr == nil) {
				t.Fatalf("令牌 = %v", pair)
			}
			live, err := s.ListSessions(context.Background(), testAccountID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.sessions >= 0 && len(live) != tc.sessions {
				t.Errorf("留下 %d 条会话，期望 %d", len(live), tc.sessions)
			}
			if tc.wantErr != nil {
				if tc.accounts.touched != 0 {
					t.Error("没登录成却记了登录时间")
				}
				return
			}
			claims, err := s.ParseAccessToken(pair.AccessToken)
			if err != nil || claims.UserID != testAccountID || claims.SessionID != live[0].ID || tc.accounts.touched != 1 {
				t.Errorf("令牌属于 %+v（%v），记登录时间 %d 次", claims, err, tc.accounts.touched)
			}
		})
	}
}
