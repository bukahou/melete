package clientsource

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func request(headers ...[2]string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.RemoteAddr = "10.0.0.9:1234"
	for _, h := range headers {
		r.Header.Add(h[0], h[1])
	}
	return r
}

// 只认约定的那一个头；别的都当认不出，⛔ 不退回谁都能写的头，也不退回上一跳的地址。
func TestLookup(t *testing.T) {
	for label, tc := range map[string]struct {
		request *http.Request
		want    string
	}{
		"IPv4":        {request([2]string{Header, "203.0.113.7"}), "203.0.113.7"},
		"IPv6 原样，不折叠": {request([2]string{Header, "2001:db8:1:2:3:4:5:6"}), "2001:db8:1:2:3:4:5:6"},
		"没有这个头":       {request(), ""},
		"只有别人能写的头":    {request([2]string{"X-Forwarded-For", "203.0.113.7"}, [2]string{"X-Real-IP", "203.0.113.7"}, [2]string{"True-Client-IP", "203.0.113.7"}), ""},
		"有两个":         {request([2]string{Header, "203.0.113.7"}, [2]string{Header, "203.0.113.8"}), ""},
		"一整条链":        {request([2]string{Header, "203.0.113.7, 203.0.113.8"}), ""},
		"不是地址":        {request([2]string{Header, "unknown"}), ""},
		"带区域的":        {request([2]string{Header, "fe80::1%eth0"}), ""},
	} {
		if got := Lookup(tc.request); got != tc.want {
			t.Errorf("%s：得到 %q，期望 %q", label, got, tc.want)
		}
	}
}

func TestKeyOf(t *testing.T) {
	for address, want := range map[string]string{
		"203.0.113.7": "203.0.113.7", "::ffff:203.0.113.7": "203.0.113.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::", "2001:db8:1:2:ffff::1": "2001:db8:1:2::", "2001:db8:1:3::1": "2001:db8:1:3::",
		"": "", "unknown": "",
	} {
		got := KeyOf(address)
		if got != want {
			t.Errorf("KeyOf(%q) = %q，期望 %q", address, got, want)
		}
		if KeyOf(got) != got {
			t.Errorf("再折叠一次变了：%q → %q", got, KeyOf(got))
		}
	}
}

func TestMiddlewarePutsAddressInContext(t *testing.T) {
	var got string
	h := Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = AddressFrom(r.Context()) }))
	h.ServeHTTP(httptest.NewRecorder(), request([2]string{Header, "203.0.113.7"}))
	if got != "203.0.113.7" {
		t.Errorf("ctx 里是 %q", got)
	}
	h.ServeHTTP(httptest.NewRecorder(), request())
	if got != "" {
		t.Errorf("认不出时应是空串，得到 %q", got)
	}
}
