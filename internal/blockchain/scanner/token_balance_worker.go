package scanner

import (
	"context"
	"fmt"
	"strings"
	"time"

	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/internal/common/redis"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

func StartTokenBalanceWorker(ctx context.Context,chainID int,rpcURL string){
	client,_ :=ethclient.Dial(rpcURL)
	seriesDB, _ := database.Mgr.GetDB("EVM")
	repo := blockchain.NewRepository(seriesDB)

	redisKey := fmt.Sprintf("chainscan:evm:token_balance:%d", chainID)

	methodID :=common.FromHex("0x70a08231")

	for {
		select{
		case <-ctx.Done():
			return
		default:
			result, err := redis.RDB.SPop(ctx, redisKey).Result()
			if err != nil {
				time.Sleep(2 * time.Second)
				continue
			}

			parts := strings.Split(result, ":")
			if len(parts) != 2 { continue }
			tokenAddr := common.HexToAddress(parts[0])
			ownerAddr := common.HexToAddress(parts[1])

			// 2. 构造 eth_call 查询 balanceOf
			// 格式：methodID + 32字节填充的地址
			data := append(methodID, common.LeftPadBytes(ownerAddr.Bytes(), 32)...)
			callMsg := ethereum.CallMsg{ To: &tokenAddr, Data: data }
			
			balanceBytes, err := client.CallContract(ctx, callMsg, nil)
			if err != nil { continue }

			// 3. 解析结果并更新数据库
			balanceInt := common.BytesToHash(balanceBytes).Big()
			repo.UpdateTokenBalance(chainID, parts[0], parts[1], balanceInt.String())
            
            // 限速，保护 RPC
            time.Sleep(50 * time.Millisecond)
		}
	}
}