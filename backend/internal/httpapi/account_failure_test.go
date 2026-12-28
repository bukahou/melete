package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/api"
)

func answer(t *testing.T, err error, signedIn bool) (*httptest.ResponseRecorder, map[string]any, string) {
	t.Helper()
	var logs bytes.Buffer
	w := httptest.NewRecorder()
	if werr := accountFailure(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), "op", err, signedIn).write(w); werr != nil {
		t.Fatal(werr)
	}
	var body map[string]any
	if uerr := json.Unmarshal(w.Body.Bytes(), &body); uerr != nil {
		t.Fatal(uerr)
	}
	return w, body, logs.String()
}

// 内核的每一个错误码都有自己的状态码、说法与原因码；已登录的接口不回 401；内部的错误文字不出去、只进日志。
func TestEveryKernelCodeHasAnAnswer(t *testing.T) {
	for _, code := range localaccount.AllCodes() {
		rule, ok := failureRules[code]
		if !ok {
			t.Errorf("%s 没有写怎么回答", code)
			continue
		}
		for _, signedIn := range []bool{false, true} {
			w, body, logs := answer(t, localaccount.NewError(code, "内部细节 secret-table"), signedIn)
			if w.Code < 400 || body["reason"] != string(code) || body["message"] != rule.message || rule.message == "" {
				t.Errorf("%s：%d %v", code, w.Code, body)
			}
			if strings.Contains(w.Body.String(), "secret-table") {
				t.Errorf("%s：内部的错误文字给了客户端", code)
			}
			if signedIn && w.Code == http.StatusUnauthorized {
				t.Errorf("%s：已登录的接口回 401，客户端会当成登录失效、把人登出", code)
			}
			if rule.broken != strings.Contains(logs, "secret-table") {
				t.Errorf("%s：不该出现的才记日志，得到 %q", code, logs)
			}
		}
	}
	if len(failureRules) != len(localaccount.AllCodes()) {
		t.Errorf("写了 %d 种，内核有 %d 种", len(failureRules), len(localaccount.AllCodes()))
	}
	if w, _, _ := answer(t, localaccount.NewError(localaccount.CodeInvalidCredentials, ""), false); w.Code != http.StatusUnauthorized {
		t.Errorf("对照：没登录的接口，口令不对是 401，得到 %d", w.Code)
	}
}

func TestThrottledSaysHowLong(t *testing.T) {
	for wait, want := range map[time.Duration]int{7 * time.Minute: 420, 0: 5, 61500 * time.Millisecond: 62} {
		w, body, _ := answer(t, &localaccount.Error{Code: localaccount.CodeThrottled, RetryAfter: wait}, false)
		if w.Code != http.StatusTooManyRequests || body["retryAfter"] != float64(want) || w.Header().Get("Retry-After") != fmt.Sprint(want) {
			t.Errorf("还要等 %v：%d %v，头 %q", wait, w.Code, body, w.Header().Get("Retry-After"))
		}
	}
	if _, body, _ := answer(t, localaccount.NewError(localaccount.CodeInvalidCredentials, ""), false); body["retryAfter"] != nil {
		t.Errorf("没被限的不带：%v", body)
	}
}

// 不是内核报的错（库断了之类）按服务出错回，原文只进日志。
func TestUnknownErrorIsMasked(t *testing.T) {
	w, body, logs := answer(t, errors.New("dial tcp 10.0.0.1"), false)
	if w.Code != http.StatusInternalServerError || strings.Contains(fmt.Sprint(body), "10.0.0.1") || !strings.Contains(logs, "10.0.0.1") {
		t.Errorf("%d %v，日志 %q", w.Code, body, logs)
	}
}

// 处理函数返回的错误（500）也不带原文。
type brokenServer struct{ api.StrictServerInterface }

func (brokenServer) Logout(context.Context, api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	return nil, errors.New("Error 1146: Table 'x.user_sessions' doesn't exist")
}

func TestInternalErrorIsMasked(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/auth/logout", strings.NewReader(`{"refreshToken":"x"}`))
	newStrictHandler(brokenServer{}).Logout(w, r)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "user_sessions") || !strings.Contains(w.Body.String(), `"message"`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// 契约里要登录的接口都不声明 401：对客户端来说 401 只有一个意思 —— 访问令牌失效了，去续期。
func TestSignedInOperationsDoNotDeclare401(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi", "melete.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	paths := strings.Split(string(raw), "\ncomponents:")[0]
	operations := regexp.MustCompile(`(?m)^    (get|post|put|delete|patch):$`).Split(paths, -1)
	public, signedIn := 0, 0
	for _, operation := range operations[1:] {
		id := regexp.MustCompile(`operationId: (\w+)`).FindStringSubmatch(operation)
		if id == nil {
			t.Fatalf("有一个接口没有 operationId：%.80s", operation)
		}
		declares := strings.Contains(operation, `"401":`)
		if strings.Contains(operation, "security: []") {
			public++
			continue
		}
		signedIn++
		if declares {
			t.Errorf("%s 要登录，却声明了 401", id[1])
		}
	}
	if public < 3 || signedIn < 10 {
		t.Fatalf("对照：认出 %d 个不用登录的、%d 个要登录的", public, signedIn)
	}
}
