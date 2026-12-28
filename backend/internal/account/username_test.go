package account

import (
	"errors"
	"regexp"
	"testing"
)

func TestGenerateFederatedUsername(t *testing.T) {
	free := func(string) (bool, error) { return false, nil }
	for name, tc := range map[string]struct{ display, want string }{
		"字母数字照用，其余去掉": {"Ada Lovelace-1_x", "AdaLovelace-1_x"},
		"清洗之后是空的":     {"学习者", "google_user"},
		"没有名字":        {"", "google_user"},
		"太长的截到 32 个字": {"abcdefghijklmnopqrstuvwxyz0123456789", "abcdefghijklmnopqrstuvwxyz012345"},
	} {
		if got, err := GenerateFederatedUsername("google", tc.display, free); err != nil || got != tc.want {
			t.Errorf("%s：(%q, %v)，期望 %q", name, got, err, tc.want)
		}
	}

	onlyBaseTaken := func(u string) (bool, error) { return u == "Ada", nil }
	if got, err := GenerateFederatedUsername("google", "Ada", onlyBaseTaken); err != nil || !regexp.MustCompile(`^Ada_\d{4}$`).MatchString(got) {
		t.Errorf("被占时：(%q, %v)，期望 Ada_四位数字", got, err)
	}
	asked := 0
	if got, err := GenerateFederatedUsername("google", "Ada", func(string) (bool, error) { asked++; return true, nil }); err == nil || asked != 4 {
		t.Errorf("一直被占：(%q, %v)，问了 %d 次；期望试 3 个后缀之后报错", got, err, asked)
	}
	broken := errors.New("库坏了")
	if _, err := GenerateFederatedUsername("google", "Ada", func(string) (bool, error) { return false, broken }); !errors.Is(err, broken) {
		t.Errorf("查重失败：%v，期望原样报错", err)
	}
}
