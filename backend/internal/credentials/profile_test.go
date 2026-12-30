package credentials

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/memstore"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// shapeOnly 只为装配得起内核，什么都查不了。
type shapeOnly struct {
	localaccount.UserReader
	localaccount.IdentifierStore
	localaccount.LocalUserCreator
	localaccount.PasswordStore
}

func (shapeOnly) FindByIdentifier(context.Context, localaccount.Identifier) (localaccount.IdentifierOwner, bool, error) {
	return localaccount.IdentifierOwner{}, false, errors.New("不该走到这里")
}

func (shapeOnly) SendMessage(context.Context, messages.Message) error { return nil }

func bareKernel(t *testing.T) *localaccount.Accounts {
	t.Helper()
	kernel, err := localaccount.NewAccounts(localaccount.Config{
		Users: shapeOnly{}, Identifiers: shapeOnly{}, Creator: shapeOnly{}, Passwords: shapeOnly{}, Messages: shapeOnly{},
		LoginCounters: memstore.NewCounters(), Codes: memstore.NewCodes(),
		Policy: localaccount.Policy{Identifiers: []localaccount.IdentifierKind{localaccount.IdentifierEmail}, Registration: localaccount.RegistrationOpen},
		Keys:   localaccount.KeyRing{Codes: localaccount.KeySet{Current: []byte(strings.Repeat("k", 32))}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return kernel
}

// 名字的边界：字数按整理过的码点数；中日文、空格、表情都行；看不见的、会弄乱版面的不行。
func TestTidyName(t *testing.T) {
	longest := strings.Repeat("名", 32)
	for given, want := range map[string]string{
		"a": "a", longest: longest, "　 " + longest + "\t": longest, "みか さん": "みか さん", "Ann  Lee": "Ann  Lee", "a&b <i>": "a&b <i>",
		"👩\u200d🚀": "👩\u200d🚀", "か\u3099": "が", strings.Repeat("e\u0301", 32): strings.Repeat("é", 32), "!": "!", "名\u200c字": "名\u200c字",
		"Admin@example.com": "Admin@example.com",
	} {
		if got, err := tidyName(given); err != nil || got != want {
			t.Errorf("%q：(%q, %v)，期望 %q", given, got, err, want)
		}
	}
	for label, bad := range map[string]string{
		"空": "", "只有空白": " 　\t", "多一个字": longest + "名", "换行": "a\nb", "回车": "a\rb", "零字节": "a\x00b", "删除符": "a\x7fb", "C1 控制": "a\u0085b",
		"行分隔": "a\u2028b", "段分隔": "a\u2029b", "改方向": "a\u202eb", "隔离符": "a\u2066b", "零宽空格": "a\u200bb", "字节序标记": "a\ufeffb", "软连字符": "a\u00adb",
		"看着是空的字母": "\u3164", "只有零宽连接符": "\u200d", "只有附加记号": "\u0301", "坏的字节": "a\xffb", "替换符": "a\ufffdb",
	} {
		if got, err := tidyName(bad); !errors.Is(err, ErrInvalidName) || got != "" {
			t.Errorf("%s：(%q, %v)", label, got, err)
		}
	}
}

// 照旧的用户名规则填的，当名字一定合规则：旧客户端自己核对过的，这边不会再说不行。
func TestLegacyUsernamesAreValidNames(t *testing.T) {
	legacy := regexp.MustCompile(legacyUsernamePattern)
	accepted := 0
	for r := rune(0); r < 0x250; r++ {
		for _, name := range []string{strings.Repeat(string(r), legacyUsernameMinLength), strings.Repeat(string(r), legacyUsernameMaxLength)} {
			if !legacy.MatchString(name) {
				continue
			}
			accepted++
			if got, err := tidyName(name); err != nil || got != name {
				t.Errorf("%q：(%q, %v)", name, got, err)
			}
		}
	}
	if accepted != 2*(26*2+10+3) {
		t.Errorf("对照：旧规则收了 %d 个", accepted)
	}
}

// 认证之后多久不用再确认：窗口之内是剩下的，过了、不知道什么时候认证的是 0；时钟差一点也不超过窗口。
func TestRecentFor(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := &Service{kernel: bareKernel(t), now: func() time.Time { return now }}
	for ago, want := range map[time.Duration]time.Duration{0: 10 * time.Minute, 4 * time.Minute: 6 * time.Minute, 10 * time.Minute: 0, time.Hour: 0, -time.Second: 10 * time.Minute} {
		if got := s.recentFor(now.Add(-ago)); got != want {
			t.Errorf("%v 之前认证的：%v，期望 %v", ago, got, want)
		}
	}
	if s.recentFor(time.Time{}) != 0 {
		t.Error("不知道什么时候认证的，要先确认")
	}
}
