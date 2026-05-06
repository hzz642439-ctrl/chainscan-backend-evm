package scanner

import (
	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/blockchain/evm"
	"chainscan-backend-evm/internal/common/redis"
	"chainscan-backend-evm/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/ethclient"
)

// Geth Prestate Tracer 返回的结构
type PrestateResult struct {
	Balance string `json:"balance"` // Hex string
	Nonce   uint64 `json:"nonce"`
}

type AccountState struct {
	Pre  PrestateResult `json:"pre"`
	Post PrestateResult `json:"post"`
}

// 修改函数签名：接收具体的 chainID 和 rpcURL
func StartTraceProcessor(ctx context.Context, repo *blockchain.Repository, chainID int, rpcURL string) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			// 1. 获取任务。注意：为了隔离，建议 Redis Key 带上 chainID
			// 这样链 A 的处理器就不会领到链 B 的任务
			redisKey := fmt.Sprintf("chainscan:evm:trace:%d", chainID)
			result, err := redis.RDB.BLPop(ctx, 5*time.Second, redisKey).Result()
			if err != nil {
				continue
			}

			var job TraceJob
			json.Unmarshal([]byte(result[1]), &job)

			// 2. 直接使用传入的 rpcURL，不再查 map
			client, err := ethclient.Dial(rpcURL)
			if err != nil {
				log.Printf("[%d] Trace 处理器连接 RPC 失败: %v", chainID, err)
				continue
			}

			// 3. 执行 Trace
			var trace evm.CallTrace
			err = client.Client().CallContext(ctx, &trace, "debug_traceTransaction", job.Hash, map[string]interface{}{"tracer": "callTracer"})

			if err != nil {
				log.Printf("[%d] Trace 失败 %s: %v", chainID, job.Hash, err)
				client.Close()
				continue
			}

			// 4. 解析并存入 Postgres
			itxs := evm.FlattenTraces(trace, job.ChainID, job.Hash, job.Height, time.Unix(job.Time, 0),  job.TxStatus,new(int))
			repo.SaveInternalTxs(job.ChainID, itxs)

			// 5. 【新增】别忘了更新内部交易涉及的地址余额
			internalAddrs := make(map[string]bool)
			for _, itx := range itxs {
				internalAddrs[itx.FromAddress] = true
				internalAddrs[itx.ToAddress] = true
			}
			if len(internalAddrs) > 0 {
				// 将这些地址也丢进该链的余额更新队列
				var addrs []interface{}
				for a := range internalAddrs {
					addrs = append(addrs, a)
				}
				balanceKey := fmt.Sprintf("chainscan:evm:balance:%d", job.ChainID)
				redis.RDB.SAdd(ctx, balanceKey, addrs...)
			}

			client.Close()
		}
	}
}

// TraceTransactionPrestate 调用节点
// StartBalanceStateProcessor 处理 prestateTracer 任务并持久化余额变动
func StartBalanceStateProcessor(ctx context.Context, repo *blockchain.Repository, chainID int, rpcURL string,nativeSymbol string) {
	log.Printf("[%d] BalanceState 处理器已启动，正在监听 Redis 队列...", chainID)

	for {
		select {
		case <-ctx.Done():
			return
		default:
			// 1. 获取任务
			redisKey := fmt.Sprintf("chainscan:evm:balance_state:%d", chainID)
			result, err := redis.RDB.BLPop(ctx, 5*time.Second, redisKey).Result()
			if err != nil {
				continue // 队列为空，继续循环
			}

			var job TraceJob // 确保你的包内定义了 TraceJob {Hash, ChainID, Height, Time}
			if err := json.Unmarshal([]byte(result[1]), &job); err != nil {
				log.Printf("[%d] 解析任务失败: %v", chainID, err)
				continue
			}

			// 2. 连接 RPC
			client, err := ethclient.Dial(rpcURL)
			if err != nil {
				log.Printf("[%d] RPC 连接失败: %v", chainID, err)
				continue
			}

			// 3. 执行 debug_traceTransaction (开启 diffMode)
			var rawResult map[string]interface{}
			traceParams := map[string]interface{}{
				"tracer": "prestateTracer",
				"tracerConfig": map[string]interface{}{
					"diffMode": true, // <--- 关键：开启后才会返回 pre 和 post 结构
				},
			}

			err = client.Client().CallContext(ctx, &rawResult, "debug_traceTransaction", job.Hash, traceParams)
			if err != nil {
				log.Printf("[%d] Trace RPC 请求失败 [%s]: %v", chainID, job.Hash, err)
				client.Close()
				continue
			}

			// 4. 解析余额变动数据
			var balanceChanges []model.TxBalanceChange

			// 提取全局 pre 和 post 字典
			preMap, _ := rawResult["pre"].(map[string]interface{})
			if preMap == nil {
				preMap, _ = rawResult["Pre"].(map[string]interface{})
			}

			postMap, _ := rawResult["post"].(map[string]interface{})
			if postMap == nil {
				postMap, _ = rawResult["Post"].(map[string]interface{})
			}

			if preMap == nil || postMap == nil {
				log.Printf("[%d] 交易 %s 无法获取全局 pre/post 字典", chainID, job.Hash)
				client.Close()
				continue
			}

			// 获取所有涉及变动的地址并集
			allAddrs := make(map[string]bool)
			for addr := range preMap {
				allAddrs[addr] = true
			}
			for addr := range postMap {
				allAddrs[addr] = true
			}

			for addr := range allAddrs {
				// 获取该地址在交易前后的状态
				preState, _ := preMap[addr].(map[string]interface{})
				postState, _ := postMap[addr].(map[string]interface{})

				// 获取余额字符串 (兼容 balance/Balance)
				getBal := func(m map[string]interface{}) string {
					if m == nil {
						return "0x0"
					}
					if v, ok := m["balance"]; ok {
						return fmt.Sprint(v)
					}
					if v, ok := m["Balance"]; ok {
						return fmt.Sprint(v)
					}
					return "0x0"
				}

				preBalStr := getBal(preState)
				postBalStr := getBal(postState)

				// 十六进制转 BigInt
				beforeBI, _ := new(big.Int).SetString(strings.TrimPrefix(preBalStr, "0x"), 16)
				afterBI, _ := new(big.Int).SetString(strings.TrimPrefix(postBalStr, "0x"), 16)
				if beforeBI == nil {
					beforeBI = big.NewInt(0)
				}
				if afterBI == nil {
					afterBI = big.NewInt(0)
				}

				// 过滤未变动的地址
				if beforeBI.Cmp(afterBI) == 0 {
					continue
				}

				changeBI := new(big.Int).Sub(afterBI, beforeBI)

				log.Printf("[%d] 解析到有效变动: %s | %s -> %s", chainID, addr, beforeBI.String(), afterBI.String())

				balanceChanges = append(balanceChanges, model.TxBalanceChange{
					TxHash:      job.Hash,
					Address:     strings.ToLower(addr),
					BeforeValue: beforeBI.String(),
					AfterValue:  afterBI.String(),
					ChangeValue: changeBI.String(),
					AssetSymbol: nativeSymbol,
					AssetType:   "native",
				})
			}

			// 5. 持久化到数据库
			if len(balanceChanges) > 0 {
				log.Printf("[%d] 交易 %s 准备存入 %d 条记录", chainID, job.Hash, len(balanceChanges))
				if err := repo.SaveBalanceChanges(job.ChainID, balanceChanges); err != nil {
					log.Printf("[%d] 数据库写入失败: %v", chainID, err)
				} else {
					log.Printf("[%d] 成功存入数据！", chainID)
				}
			} else {
				log.Printf("[%d] 交易 %s 无余额变动", chainID, job.Hash)
			}

			client.Close()
		}
	}
}
