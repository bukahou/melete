package identitykernel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// SHA-1("password") = 5BAA6 1E4C9B93F3F0682250B6CF8331B7EE68FD8
const (
	samplePassword = "password"
	samplePrefix   = "5BAA6"
	sampleSuffix   = "1E4C9B93F3F0682250B6CF8331B7EE68FD8"
)

func TestBreachLookup(t *testing.T) {
	release := make(chan struct{})
	answers := map[string]http.HandlerFunc{
		"泄露过":   func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sampleSuffix + ":12\r\n")) },
		"没有泄露":  func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sampleSuffix + ":0\r\n")) },
		"一直不回":  func(_ http.ResponseWriter, r *http.Request) { waitFor(r, release) },
		"回到一半停": func(w http.ResponseWriter, r *http.Request) { w.(http.Flusher).Flush(); waitFor(r, release) },
		"接了就断": func(w http.ResponseWriter, _ *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		},
		"报错": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
	}
	const limit = 200 * time.Millisecond
	for label, answer := range answers {
		t.Run(label, func(t *testing.T) {
			srv := httptest.NewServer(answer)
			defer srv.Close()
			checker := PwnedPasswordsAt(srv.URL, limit)
			for attempt := 1; attempt <= 2; attempt++ {
				began := time.Now()
				got, err := checker.Check(context.Background(), samplePassword)
				if took := time.Since(began); took > limit+time.Second {
					t.Fatalf("等了 %v，上限是 %v", took, limit)
				}
				switch label {
				case "泄露过", "没有泄露":
					if want := map[string]localaccount.BreachVerdict{"泄露过": localaccount.BreachFound, "没有泄露": localaccount.BreachClean}[label]; got.Verdict != want || err != nil {
						t.Fatalf("得到 %v %v", got, err)
					}
				default:
					if got.Verdict != localaccount.BreachUnknown || err == nil {
						t.Fatalf("没查成要说没查成：%v %v", got, err)
					}
					for _, secret := range []string{samplePassword, samplePrefix, sampleSuffix, srv.URL} {
						if strings.Contains(err.Error(), secret) {
							t.Errorf("原因里有 %s：%v", secret, err)
						}
					}
					if want := map[int]string{1: "第 1 次", 2: "第 2 次"}[attempt]; !strings.Contains(err.Error(), want) {
						t.Errorf("要数得出第几次：%v", err)
					}
				}
			}
		})
	}
	close(release)
}

func waitFor(r *http.Request, release <-chan struct{}) {
	select {
	case <-r.Context().Done():
	case <-release:
	}
}
