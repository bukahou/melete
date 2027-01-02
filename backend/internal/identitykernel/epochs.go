package identitykernel

import (
	"context"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/ttlcache"
)

// maxRecentEpochs 同时记着多少个人的吊销纪元。
const maxRecentEpochs = 10_000

// revocationEpochs 吊销纪元的存储。读写都直接到库；另给一个记着最近几秒的只读口（recent），供每个请求核对令牌。
//
// 本进程里推进纪元时把记着的全部忘掉，所以只有一个副本时，踢人立刻生效；多个副本时，别的副本最多晚 auth.RevocationLag。
type revocationEpochs struct {
	localaccount.EpochStore
	seen *ttlcache.Cache[string, knownEpoch]
}

type knownEpoch struct {
	at    time.Time
	found bool
}

func newRevocationEpochs(store localaccount.EpochStore) *revocationEpochs {
	return &revocationEpochs{EpochStore: store, seen: ttlcache.New[string, knownEpoch](auth.RevocationLag, maxRecentEpochs, time.Now)}
}

// AdvanceEpoch 推进纪元。出错时也忘掉：可能已经写进去了。
func (e *revocationEpochs) AdvanceEpoch(ctx context.Context, key string, epoch time.Time) error {
	defer e.seen.Clear()
	return e.EpochStore.AdvanceEpoch(ctx, key, epoch)
}

func (e *revocationEpochs) recent() localaccount.EpochStore { return recentEpochs{e} }

type recentEpochs struct{ *revocationEpochs }

func (r recentEpochs) LoadEpoch(ctx context.Context, key string) (time.Time, bool, error) {
	known, err := r.seen.Load(ctx, key, func(ctx context.Context) (knownEpoch, error) {
		at, found, err := r.EpochStore.LoadEpoch(ctx, key)
		return knownEpoch{at, found}, err
	})
	return known.at, known.found, err
}
