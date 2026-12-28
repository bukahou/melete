// Package clientsource 是「这个请求从哪里来」的唯一判据：登录防护的计数、限频率、会话记下的地址，都用这一份。
//
// # 只认 CF-Connecting-IP
//
// 从公网进来的请求都经过 Cloudflare，这个头由它写，访客自己带来的同名头进不来。网页是服务端替浏览器调本接口，
// 由它把自己收到的那一个原样转交。⛔ 刻意【不】退回 X-Forwarded-For 或对端地址：
//   - X-Forwarded-For 谁都能随便写。拿它当计数键，每次换一个值就是一个全新的计数，防护形同虚设。
//   - 对端地址永远是上一跳（网关，或网页的服务端），对所有人都是同一个值。拿它当键，到了门槛【所有人】一起被拒。
//
// # 完整地址与计数键是两样东西
//
// 设备列表显示完整地址；计数与限频率用 KeyOf 折叠过的键：一个 IPv6 用户通常拿到整个 /64，按单个地址计等于没有限制。
//
// # 认不出时是空串
//
// 下游据此跳过来源这一维（账号那一维照常）。⛔ 不能换成一个固定值：那等于把所有认不出的人算成一个来源，会一起被锁住。
package clientsource

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
)

// Header 访客地址所在的请求头。
const Header = "CF-Connecting-IP"

// Lookup 解析请求的来源地址（完整的，原样）；没有这个头、有好几个、或不是一个地址时返回空串。
func Lookup(r *http.Request) string {
	values := r.Header.Values(Header)
	if len(values) != 1 {
		return ""
	}
	raw := strings.TrimSpace(values[0])
	// 带区域的地址（fe80::1%eth0）不是访客的公网地址
	if addr, err := netip.ParseAddr(raw); err != nil || addr.Zone() != "" {
		return ""
	}
	return raw
}

// KeyOf 计数与限频率用的键：IPv4 按单个地址，IPv6 按 /64（给这一段的起始地址）；不是合法地址（含空串）返回空串。
//
// ⭐ 键本身也是一个合法地址，再折叠一次不变。
func KeyOf(address string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	network, err := addr.Prefix(64)
	if err != nil {
		return ""
	}
	return network.Addr().String()
}

type addressKey struct{}

// WithAddress 把解析好的来源地址放进 ctx。
func WithAddress(ctx context.Context, address string) context.Context {
	return context.WithValue(ctx, addressKey{}, address)
}

// AddressFrom 取出 ctx 里的来源地址；没放过或认不出都是空串 —— 两者的处置相同，调用方不必区分。
func AddressFrom(ctx context.Context) string {
	address, _ := ctx.Value(addressKey{}).(string)
	return address
}

// Middleware 解析一次来源地址放进 ctx。认不出不拦请求，也不在这里记日志：网页服务端替人读题目的请求本来就不带它，
// 要紧的只有登录，那里由身份内核与限频率各自留痕。
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(WithAddress(r.Context(), Lookup(r))))
	})
}
