package ttlcache

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCache(t *testing.T) {
	clock := time.Unix(1_700_000_000, 0)
	c := New[int, string](3*time.Second, 10, func() time.Time { return clock })
	queries := 0
	load := func(key int, answer string, err error) (string, error) {
		return c.Load(t.Context(), key, func(context.Context) (string, error) { queries++; return answer, err })
	}
	if v, _ := load(1, "旧", nil); v != "旧" {
		t.Fatal(v)
	}
	clock = clock.Add(2999 * time.Millisecond)
	if v, _ := load(1, "新", nil); v != "旧" || queries != 1 {
		t.Errorf("没过期时不该再查：%q，查了 %d 次", v, queries)
	}
	clock = clock.Add(time.Millisecond)
	if v, _ := load(1, "新", nil); v != "新" || queries != 2 {
		t.Errorf("过期之后要重查：%q，查了 %d 次", v, queries)
	}
	c.Clear()
	if v, _ := load(1, "更新", nil); v != "更新" {
		t.Errorf("清掉之后要重查：%q", v)
	}

	// 查失败的不记
	broken := errors.New("库坏了")
	if _, err := load(2, "", broken); !errors.Is(err, broken) {
		t.Errorf("得到 %v", err)
	}
	if v, err := load(2, "好了", nil); v != "好了" || err != nil {
		t.Errorf("得到 %q %v", v, err)
	}

	// 查询途中被清掉的，旧结果不留下
	if _, err := c.Load(t.Context(), 3, func(context.Context) (string, error) { c.Clear(); return "旧", nil }); err != nil {
		t.Fatal(err)
	}
	if v, _ := load(3, "新", nil); v != "新" {
		t.Errorf("清掉之前查到的结果留下来了：%q", v)
	}

	for key := range 1000 {
		_, _ = load(key, "x", nil)
		if n := len(c.entries); n > 10 {
			t.Fatalf("上限 10 条，存了 %d 条", n)
		}
	}
}
