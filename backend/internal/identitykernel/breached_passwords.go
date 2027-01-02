package identitykernel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

const (
	pwnedPasswordsURL = "https://api.pwnedpasswords.com"
	// breachLookupLimit 查一次最多等多久，连读完回答在内；到了就当没查成
	breachLookupLimit = 2 * time.Second
)

// PwnedPasswords 查 Have I Been Pwned：只把口令 SHA-1 的前 5 位发出去。查不成时放行并留痕，命中就不收（见 LocalConfig.Breach）。
func PwnedPasswords() localaccount.BreachChecker {
	return PwnedPasswordsAt(pwnedPasswordsURL, breachLookupLimit)
}

// PwnedPasswordsAt 同上，换一个地址与等的上限。
func PwnedPasswordsAt(baseURL string, limit time.Duration) localaccount.BreachChecker {
	return &breachLookup{BreachChecker: localaccount.NewPwnedBreachChecker(
		localaccount.WithPwnedBaseURL(baseURL), localaccount.WithPwnedHTTPClient(&http.Client{Timeout: limit}),
	)}
}

// breachLookup 查不成时换一个能写进日志的原因：内核给的那一个里有查询的网址，网址末尾就是哈希的前 5 位。
type breachLookup struct {
	localaccount.BreachChecker
	failed atomic.Int64
}

func (b *breachLookup) Check(ctx context.Context, password string) (localaccount.BreachResult, error) {
	result, err := b.BreachChecker.Check(ctx, password)
	if err == nil {
		return result, nil
	}
	if request := (*url.Error)(nil); errors.As(err, &request) {
		err = fmt.Errorf("请求泄露库失败: %w", request.Err)
	}
	return result, fmt.Errorf("启动以来第 %d 次: %w", b.failed.Add(1), err)
}
