package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// contractDeliveredLua 合约已交付计数的原子递增脚本。
//
// 语义（对应 .agent/backend/tech-stack.md §2.2）：
//   - KEYS[1] = contract:delivered:{id}
//   - ARGV[1] = lock_count（锁定请求数）
//   - ARGV[2] = ttl（秒；首次递增时设置）
//
// 返回：>0 当前已交付数；-1 已达量，调用方必须转入 ADX，不得超量。
// 该脚本必须在 Redis 侧原子执行，禁止在 Go 侧用 GET + INCR 两步拼装。
const contractDeliveredLua = `
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
local lock = tonumber(ARGV[1])
if cur >= lock then
  return -1
end
local nxt = redis.call('INCR', KEYS[1])
if nxt == 1 then
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
if nxt > lock then
  redis.call('DECR', KEYS[1])
  return -1
end
return nxt
`

// ContractCounter 基于 Redis Lua 的合约交付计数器。
// 依赖 redis.UniversalClient，便于在单测中注入 miniredis。
type ContractCounter struct {
	client redis.UniversalClient
	sha    string
}

// NewContractCounter 预加载脚本并缓存 SHA，后续使用 EVALSHA 调用。
func NewContractCounter(ctx context.Context, client redis.UniversalClient) (*ContractCounter, error) {
	if client == nil {
		return nil, fmt.Errorf("store: nil redis client")
	}
	sha, err := client.ScriptLoad(ctx, contractDeliveredLua).Result()
	if err != nil {
		return nil, fmt.Errorf("store: load contract script: %w", err)
	}
	return &ContractCounter{client: client, sha: sha}, nil
}

// ContractDeliveredKey 返回合约已交付计数的 Redis 键。
func ContractDeliveredKey(contractID string) string {
	return "contract:delivered:" + contractID
}

// Deliver 尝试为合约占用一次交付额度。
//
// 返回值：>0 成功且为递增后的已交付数；-1 表示已达 lockCount，调用方应转入 ADX。
// ttl 小于等于 0 时使用 24 小时兜底，避免出现无 TTL 的计数键。
func (c *ContractCounter) Deliver(ctx context.Context, contractID string, lockCount int64, ttl time.Duration) (int64, error) {
	if lockCount <= 0 {
		return -1, nil
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	key := ContractDeliveredKey(contractID)
	ttlSeconds := int64(ttl / time.Second)
	if ttlSeconds <= 0 {
		ttlSeconds = 1
	}

	n, err := c.client.EvalSha(ctx, c.sha, []string{key}, lockCount, ttlSeconds).Int64()
	if err != nil && isNoScript(err) {
		// Redis 重启或脚本缓存被清空时重新加载一次，保证可用性。
		sha, loadErr := c.client.ScriptLoad(ctx, contractDeliveredLua).Result()
		if loadErr != nil {
			return 0, fmt.Errorf("store: reload contract script: %w", loadErr)
		}
		c.sha = sha
		n, err = c.client.EvalSha(ctx, c.sha, []string{key}, lockCount, ttlSeconds).Int64()
	}
	if err != nil {
		return 0, fmt.Errorf("store: deliver contract %s: %w", contractID, err)
	}
	return n, nil
}

func isNoScript(err error) bool {
	return err != nil && strings.Contains(err.Error(), "NOSCRIPT")
}
