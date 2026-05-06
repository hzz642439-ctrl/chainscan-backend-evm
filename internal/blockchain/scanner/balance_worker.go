package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/internal/common/redis"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

// StartBalanceWorker 启动余额更新服务
// StartBalanceWorker 启动余额与统计信息更新服务
// StartBalanceWorker 完整升级版：支持任务解析、聚合统计、高度更新
func StartBalanceWorker(ctx context.Context, chainID int, rpcURL string) {
	client, err := ethclient.Dial(rpcURL)
	if err != nil {
		log.Printf("[%d] BalanceWorker 无法连接 RPC: %v", chainID, err)
		return
	}
	
	// 获取物理库连接
	seriesDB, _ := database.Mgr.GetDB("EVM")
	repo := blockchain.NewRepository(seriesDB)

	redisKey := fmt.Sprintf("chainscan:evm:balance:%d", chainID)
	
	// 定义统计需要的表名
	txTable := fmt.Sprintf("chain_%d.transactions", chainID)
	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)

	log.Printf("[%d] BalanceWorker 已启动，等待 JSON 任务队列...", chainID)

	for {
		select {
		case <-ctx.Done():
			return
		default:
			// 1. 从 Redis 弹出一个 JSON 任务字符串
			val, err := redis.RDB.SPop(ctx, redisKey).Result()
			if err != nil {
				time.Sleep(2 * time.Second)
				continue
			}

			// --- 新增：解析 JSON 任务 ---
			var task struct {
				Addr  string `json:"addr"`
				Block uint64 `json:"block"`
			}
			if err := json.Unmarshal([]byte(val), &task); err != nil {
				// 兼容性处理：如果解析失败，尝试把 val 当作纯地址处理（防止老任务残留）
				log.Printf("[%d] 解析任务失败，尝试作为纯地址处理: %v", chainID, err)
				task.Addr = val
				task.Block = 0 // 未知高度
			}

			addr := strings.ToLower(task.Addr)

			// 2. 调用 RPC 获取“真理”状态
			account := common.HexToAddress(addr)
			balance, err := client.BalanceAt(ctx, account, nil)
			if err != nil {
				log.Printf("[%d] 获取余额失败 %s: %v", chainID, addr, err)
				continue 
			}
			
			code, err := client.CodeAt(ctx, account, nil)
			isContract := err == nil && len(code) > 2

			// --- 3. 数据库聚合统计逻辑 ---
			
			// A. 统计交易总数 (发送 + 接收)
			var txCount int64
			seriesDB.Table(txTable).Where("from_address = ? OR to_address = ?", addr, addr).Count(&txCount)

			// B. 统计代币转账总数 (发送 + 接收)
			var transferCount int64
			seriesDB.Table(ttTable).Where("from_address = ? OR to_address = ?", addr, addr).Count(&transferCount)

			// C. 统计作为发送者累计消耗的 Gas
			var gasConsumed uint64
			seriesDB.Table(txTable).Where("from_address = ?", addr).Select("COALESCE(SUM(gas_used), 0)").Scan(&gasConsumed)

			// 4. 更新到 PostgreSQL (现在传入 8 个参数)
			// 参数顺序：chainID, addr, balance, txCount, transferCount, gasConsumed, lastUpdatedBlock, isContract
			err = repo.UpdateAddressState(
				chainID, 
				addr, 
				balance.String(), 
				uint64(txCount), 
				uint64(transferCount), 
				gasConsumed, 
				task.Block, // <--- 传入区块高度
				isContract,
			)
			if err != nil {
				log.Printf("[%d] 更新地址 %s 数据库失败: %v", chainID, addr, err)
			}

			// 5. 限速，平衡 RPC 和数据库负载
			time.Sleep(50 * time.Millisecond)
		}
	}
}