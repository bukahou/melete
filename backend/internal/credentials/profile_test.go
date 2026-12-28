package credentials

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/memstore"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// shapeOnly 只问内核「用户名的写法行不行」：写法过了就会来查有没有人用，那时报错收场。
type shapeOnly struct {
	localaccount.UserReader
	localaccount.IdentifierStore
	localaccount.LocalUserCreator
	localaccount.PasswordStore
}

func (shapeOnly) FindByIdentifier(context.Context, localaccount.Identifier) (localaccount.IdentifierOwner, bool, error) {
	return localaccount.IdentifierOwner{}, false, errors.New("写法过了")
}

func (shapeOnly) SendMessage(context.Context, messages.Message) error { return nil }

func kernelForShapes(t *testing.T) *localaccount.Accounts {
	t.Helper()
	kernel, err := localaccount.NewAccounts(localaccount.Config{
		Users: shapeOnly{}, Identifiers: shapeOnly{}, Creator: shapeOnly{}, Passwords: shapeOnly{}, Messages: shapeOnly{},
		LoginCounters: memstore.NewCounters(), Codes: memstore.NewCodes(),
		Policy: localaccount.Policy{UsernameRequired: true, Registration: localaccount.RegistrationOpen},
		Keys:   localaccount.KeyRing{Codes: localaccount.KeySet{Current: []byte(strings.Repeat("k", 32))}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return kernel
}

// 公开给页面的用户名规则与内核执行的一致：半角里逐个字符核对，内核收的我们都收、它不收的我们也不收。
// 半角以外的一律不收 —— 内核会把全角换成半角，换完的名字没有查过重。
func TestUsernamePatternMatchesKernel(t *testing.T) {
	kernel := kernelForShapes(t)
	accepted := 0
	for r := rune(0); r < 0x250; r++ {
		name := "abc" + string(r) + "d"
		err := kernel.Registration.Start(context.Background(), localaccount.RegistrationStart{Username: name, Email: "a@example.test"})
		code := localaccount.CodeOf(err)
		if code != localaccount.CodeInvalidUsername && code != localaccount.CodeLookupUnavailable {
			t.Fatalf("%q：%v", name, err)
		}
		byKernel, byUs := code == localaccount.CodeLookupUnavailable, usernameForm.MatchString(name)
		if byUs && !byKernel || r < 0x80 && byKernel != byUs {
			t.Errorf("%q：内核收 = %v，我们收 = %v", name, byKernel, byUs)
		}
		if byUs {
			accepted++
		}
	}
	if accepted != 26*2+10+3 {
		t.Errorf("对照：收了 %d 种字符", accepted)
	}
}

// 认证之后多久不用再确认：窗口之内是剩下的，过了、不知道什么时候认证的是 0；时钟差一点也不超过窗口。
func TestRecentFor(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := &Service{kernel: kernelForShapes(t), now: func() time.Time { return now }}
	for ago, want := range map[time.Duration]time.Duration{0: 10 * time.Minute, 4 * time.Minute: 6 * time.Minute, 10 * time.Minute: 0, time.Hour: 0, -time.Second: 10 * time.Minute} {
		if got := s.recentFor(now.Add(-ago)); got != want {
			t.Errorf("%v 之前认证的：%v，期望 %v", ago, got, want)
		}
	}
	if s.recentFor(time.Time{}) != 0 {
		t.Error("不知道什么时候认证的，要先确认")
	}
}
