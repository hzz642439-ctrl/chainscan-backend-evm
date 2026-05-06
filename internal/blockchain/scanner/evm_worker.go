package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"strconv"
	"strings"
	"time"

	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/blockchain/evm"
	"chainscan-backend-evm/internal/common/redis"
	"chainscan-backend-evm/internal/model"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

type EVMWorker struct {
	Config model.ChainConfig      // 完整的链配置
	Repo   *blockchain.Repository // 绑定了对应系列库的仓库
}

// 现在直接传整个 cfg 结构体，最省事
func NewEVMWorker(cfg model.ChainConfig, repo *blockchain.Repository) *EVMWorker {
	return &EVMWorker{
		Config: cfg,
		Repo:   repo,
	}
}

type TraceJob struct {
	Hash     string `json:"hash"`
	ChainID  int    `json:"chain_id"`
	Height   uint64 `json:"height"`
	Time     int64  `json:"time"`
	TxStatus int    `json:"tx_status"` // 核心新增：主交易的收据状态 (1 或 0)
}
type BlockUIResponse struct {
	Height          uint64  `json:"height"`
	Timestamp       int64   `json:"timestamp"` // Unix 时间戳，前端计算 "X mins ago"
	Size            uint64  `json:"size"`
	Miner           model.AddressIdentity `json:"miner"` // 改为对象
	TxCount         int     `json:"tx_count"`
	GasUsed         string  `json:"gas_used"`
	GasLimit        string  `json:"gas_limit"`
	GasTargetChange float64 `json:"gas_targetchange"` // 目标增长百分比
	Utilization     string  `json:"utilization"`      // 区块利用率 (百分比字符串)
	BurntFees       string  `json:"burnt_fees"`       // 销毁费用 (格式化后)
	Reward          string  `json:"reward"`           // 区块奖励 (格式化后)
	BaseFee         string  `json:"base_fee"`         // Base Fee (Gwei 字符串)
	Symbol          string  `json:"symbol"`           // 币种，如 pETH
}

var (
	// ERC-165 接口检测方法 ID
	funcSupportInterface = "0x01ffc9a7" // supportsInterface(interfaceId)

	// 常见的标准接口 ID
	InterfaceID_ERC721  = "0x80ac58cd"
	InterfaceID_ERC1155 = "0xd9b67a26"
)

const ERC20TransferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

func (w *EVMWorker) Start(ctx context.Context) {
	client, err := ethclient.Dial(w.Config.RPC)
	if err != nil {
		log.Fatalf("[%d]无法连接到RPC:%v", w.Config.ID, err)
	}
	log.Printf("[%d]扫描器已启动，目标:%s", w.Config.ID, w.Config.RPC)

	// 1. 从数据库获取最后扫到的高度
	lastHeight, err := w.Repo.GetLastBlockHeight(w.Config.ID)
	if err != nil {
		log.Printf("[%d]查询起始高度失败: %v", w.Config.ID, err)
		return
	}

	currentHeight := uint64(0)
	
	// --- 核心修复逻辑开始 ---
	if lastHeight > 0 {
		// 场景 A：数据库已经有数据了，接力扫
		currentHeight = lastHeight + 1
	} else {
		// 场景 B：数据库是空的 (lastHeight == 0)
		// 检查配置里是否指定了起始扫描高度
		if w.Config.StartBlockNumber > 0 {
			currentHeight = w.Config.StartBlockNumber
			log.Printf("[%d] 数据库为空，识别到配置起始高度: %d", w.Config.ID, currentHeight)
		} else {
			// 场景 C：数据库空且没配置，从 0 开始
			currentHeight = 0
		}
	}
	// --- 核心修复逻辑结束 ---

	log.Printf("[%d]扫描器启动成功。当前数据库高度：%d, 从区块%d 开始同步", w.Config.ID, lastHeight, currentHeight)

	for {
		select {
		case <-ctx.Done():
			return
		default:
			// 获取链上最新高度
			chainHeight, err := client.BlockNumber(ctx)
			if err != nil {
				log.Printf("[%d]获取链上高度失败:%v", w.Config.ID, err)
				time.Sleep(5 * time.Second)
				continue
			}

			// 如果当前要扫的高度还没产生，等待
			if currentHeight > chainHeight {
				time.Sleep(2 * time.Second)
				continue
			}

			// 同步区块
			if err := w.syncBlock(ctx, client, currentHeight); err != nil {
				log.Printf("[%d]同步区块%d 失败:%v", w.Config.ID, currentHeight, err)
				time.Sleep(2 * time.Second)
				continue
			}
			
			// 只有成功同步后，内存高度才自增
			currentHeight++
		}
	}
}

func (w *EVMWorker) syncBlock(ctx context.Context, client *ethclient.Client, height uint64) error {
	// 1. 获取原始区块数据
	block, err := client.BlockByNumber(ctx, big.NewInt(int64(height)))
	if err != nil {
		return err
	}
	staticReward, ok := new(big.Int).SetString(w.Config.StaticBlockReward, 10)
	if !ok {
		staticReward = big.NewInt(0) // 如果配置解析失败，默认为 0
	}
	// 初始化数据容器
	activeAddresses := make(map[string]bool)
	activeAddresses[strings.ToLower(block.Coinbase().Hex())] = true // 矿工地址

	totalTips := new(big.Int).Set(staticReward)
	totalBurnt := big.NewInt(0)
	baseFee := block.BaseFee()

	var dbLogs []model.Log // 存放本块所有日志
	var dbWithdrawals []model.Withdrawal
	var dbDeposits []model.Deposit
	var dbTokenTransfers []model.TokenTransfer
	var dbTxs []model.Transaction

	// --- 2. 处理提款 (Withdrawals) ---
	if w.Config.EnableWithdrawal {
		for _, wd := range block.Withdrawals() {
			toAddr := strings.ToLower(wd.Address.Hex())
			dbWithdrawals = append(dbWithdrawals, model.Withdrawal{
				ChainID:        w.Config.ID,
				Index:          wd.Index,
				ValidatorIndex: wd.Validator,
				BlockHeight:    height,
				ToAddress:      toAddr,
				Value:          fmt.Sprintf("%d", wd.Amount), // 原始单位 Gwei
				Timestamp:      time.Unix(int64(block.Time()), 0),
			})
			activeAddresses[toAddr] = true
		}
	}
	// 统计当前块中各地址出现的频率
	addrChangeCount := make(map[string]int)
	// --- 3. 循环处理交易列表 ---
	for _, tx := range block.Transactions() {
		

		// B. 获取收据 (Status, GasUsed, Logs)
		receipt, err := client.TransactionReceipt(ctx, tx.Hash())
		if err != nil {
			log.Printf("[%d] 获取收据失败 %s: %v", w.Config.ID, tx.Hash().Hex(), err)
			continue
		}

		// A. 派发异步 Trace 任务 (只有合约调用或创建才需要)
		if len(tx.Data()) > 0 || tx.To() == nil {
			w.dispatchTraceJob(ctx, tx.Hash().Hex(), height, int64(block.Time()),int(receipt.Status))
		}
		if tx.Value().Sign() > 0 || len(tx.Data()) > 0 {
			w.dispatchBalanceStateJob(ctx, tx.Hash().Hex(), height, int64(block.Time()))
		}

		// --- 提取原始日志 ---
		for _, l := range receipt.Logs {
			dbLog := model.Log{
				ChainID:     w.Config.ID,
				TxHash:      tx.Hash().Hex(),
				BlockHeight: height,
				LogIndex:    l.Index,

				Address:     strings.ToLower(l.Address.Hex()),
				Data:        fmt.Sprintf("0x%x", l.Data),
				Timestamp:   time.Unix(int64(block.Time()), 0),
			}

			// 处理 Topics (最多4个)
			if len(l.Topics) > 0 {
				dbLog.Topic0 = l.Topics[0].Hex()
			}
			if len(l.Topics) > 1 {
				dbLog.Topic1 = l.Topics[1].Hex()
			}
			if len(l.Topics) > 2 {
				dbLog.Topic2 = l.Topics[2].Hex()
			}
			if len(l.Topics) > 3 {
				dbLog.Topic3 = l.Topics[3].Hex()
			}

			dbLogs = append(dbLogs, dbLog)
		}

		// C. 解析基础地址
		signer := types.LatestSignerForChainID(tx.ChainId())
		from, _ := types.Sender(signer, tx)
		fromAddr := strings.ToLower(from.Hex())
		toAddr := ""
		if tx.To() != nil {
			toAddr = strings.ToLower(tx.To().Hex())
		}
		if tx.To() == nil {
        // 1. 这是一个创建合约的交易，获取收据拿到新合约地址
        	if  receipt.ContractAddress != (common.Address{}) {
            	contractAddr := strings.ToLower(receipt.ContractAddress.Hex())
            
			// 2. 构造合约基础数据
				newContract := model.Contract{
				ChainID:      w.Config.ID,
				Address:      contractAddr,
				Creator:      fromAddr,
				DeployTxHash: strings.ToLower(tx.Hash().Hex()),
				BlockHeight:  height,                     // 现在字段存在了
				Timestamp:    time.Unix(int64(block.Time()), 0), // 现在字段存在了
				}
			
			// 3. 调用 Repository 保存
			if err := w.Repo.SaveContractBaseInfo(w.Config.ID, newContract); err != nil {
				log.Printf("[%d] 保存合约基础信息失败: %v", w.Config.ID, err)
				}
			redis.RDB.Del(ctx, fmt.Sprintf("chainscan:identity:%d:%s", w.Config.ID, contractAddr))
        	}

    	}

		activeAddresses[fromAddr] = true
		if toAddr != "" {
			activeAddresses[toAddr] = true
		}

		addrChangeCount[fromAddr]++
		if toAddr != "" {
			addrChangeCount[toAddr]++
		}

		// D. 核心：计算奖励与销毁 (适配 EIP-1559 与 Legacy)
		gasUsed := big.NewInt(int64(receipt.GasUsed))
		gasPrice := tx.GasPrice()
		if baseFee != nil {
			// EIP-1559 模式
			txBurnt := new(big.Int).Mul(baseFee, gasUsed)
			totalBurnt.Add(totalBurnt, txBurnt)

			tipPerGas := new(big.Int).Sub(gasPrice, baseFee)
			txTip := new(big.Int).Mul(tipPerGas, gasUsed)
			totalTips.Add(totalTips, txTip) // 将小费加到基础奖励之上
		} else {
			// Legacy 模式
			txFee := new(big.Int).Mul(gasPrice, gasUsed)
			totalTips.Add(totalTips, txFee)
		}

		// E. 核心：解析日志 (代币转账 & 存款)
		inputData := fmt.Sprintf("0x%x", tx.Data())
		methodName := evm.ParseMethod(inputData, toAddr)

		for _, logItem := range receipt.Logs {
			// 1) 识别 ERC20/NFT Transfer 事件
			if len(logItem.Topics) > 0 && logItem.Topics[0].Hex() == "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef" {
				tokenContract := strings.ToLower(logItem.Address.Hex())

				transfer := model.TokenTransfer{
					ChainID:         w.Config.ID,
					Hash:            tx.Hash().Hex(),
					BlockHeight:     height,
					Method:          methodName,
					ContractAddress: tokenContract,
					Timestamp:       time.Unix(int64(block.Time()), 0),
				}

				// ERC-20 (3 topics)
				if len(logItem.Topics) == 3 {
					transfer.FromAddress = strings.ToLower(common.HexToAddress(logItem.Topics[1].Hex()).Hex())
					transfer.ToAddress = strings.ToLower(common.HexToAddress(logItem.Topics[2].Hex()).Hex())
					transfer.Amount = common.BytesToHash(logItem.Data).Big().String()
					w.ensureTokenExists(ctx, client, tokenContract,false)
				} else if len(logItem.Topics) == 4 { // ERC-721 NFT (4 topics)
					transfer.FromAddress = strings.ToLower(common.HexToAddress(logItem.Topics[1].Hex()).Hex())
					transfer.ToAddress = strings.ToLower(common.HexToAddress(logItem.Topics[2].Hex()).Hex())
					transfer.TokenID = logItem.Topics[3].Big().String()
					transfer.Amount = "1"
					w.ensureTokenExists(ctx, client, tokenContract,true)
				}

				dbTokenTransfers = append(dbTokenTransfers, transfer)

				// 触发代币元数据发现和余额更新任务
				
				w.dispatchTokenBalanceJob(ctx, tokenContract, logItem)
			}

			// 1. 初始化 EIP-1559 相关的默认值

			// 2) 识别存款合约动作 (配置驱动)
			if w.Config.EnableStaking && w.Config.DepositContract != "" {
				if strings.ToLower(logItem.Address.Hex()) == strings.ToLower(w.Config.DepositContract) &&
					len(logItem.Topics) > 0 && logItem.Topics[0].Hex() == strings.ToLower(w.Config.DepositTopic) {
					dbDeposits = append(dbDeposits, model.Deposit{
						ChainID:        w.Config.ID,
						Hash:           tx.Hash().Hex(),
						BlockHeight:    height,
						Timestamp:      time.Unix(int64(block.Time()), 0),
						Value:          tx.Value().String(),
						DepositAddress: fromAddr,
						Status:         int(receipt.Status),
						PublicKey:      fmt.Sprintf("0x%x", logItem.Data),
					})
				}
			}
		}
		maxFee := "0"
		maxPriorityFee := "0"

		// 2. 如果是 EIP-1559 交易，提取对应字段
		if tx.Type() == 2 {
			if tx.GasFeeCap() != nil {
				maxFee = tx.GasFeeCap().String()
			}
			if tx.GasTipCap() != nil {
				maxPriorityFee = tx.GasTipCap().String()
			}
		}
		// F. 构造主交易模型
		dbTxs = append(dbTxs, model.Transaction{
			ChainID:        w.Config.ID,
			Hash:           strings.ToLower(tx.Hash().Hex()),
			BlockHeight:    height,
			FromAddress:    fromAddr,
			ToAddress:      toAddr,
			Value:          tx.Value().String(),
			Nonce:          tx.Nonce(),
			GasPrice:       gasPrice.String(),
			GasLimit:       tx.Gas(),
			GasUsed:        receipt.GasUsed,
			Status:         int(receipt.Status),
			InputData:      inputData,
			Method:         methodName,
			TxType:         uint8(tx.Type()),
			Timestamp:      time.Unix(int64(block.Time()), 0),
			MaxFee:         maxFee,
			MaxPriorityFee: maxPriorityFee,
		})

		// if tx.Type() == 2 { // DynamicFeeTx (EIP-1559)
		// dbTxs.MaxFee = tx.GasFeeCap().String()
		// dbTxs.MaxPriorityFee = tx.GasTipCap().String()
		// }
	}

	uUsed := float64(block.GasUsed())
	gasLimit := float64(block.GasLimit())
	gasTarget := gasLimit / 2
	var gasTargetChange float64
	if gasTarget > 0 {
		// 公式: (Used - Target) / Target * 100
		gasTargetChange = ((uUsed - gasTarget) / gasTarget) * 100
	}

	// --- 4. 构造区块模型 ---
	dbBlock := &model.Block{
		ChainID:         w.Config.ID,
		Height:          height,
		Hash:            strings.ToLower(block.Hash().Hex()),
		ParentHash:      strings.ToLower(block.ParentHash().Hex()),
		Miner:           strings.ToLower(block.Coinbase().Hex()),
		Nonce:       fmt.Sprintf("0x%016x", block.Nonce()), 
		TxCount:         len(block.Transactions()),
		Size:            block.Size(),
		GasLimit:        fmt.Sprintf("%d", block.GasLimit()),
		GasUsed:         fmt.Sprintf("%d", block.GasUsed()),
		GasTargetChange: gasTargetChange,
		Timestamp:       time.Unix(int64(block.Time()), 0),
		BaseFee:         "0",
		BurntFees:       totalBurnt.String(),
		BlockReward:     totalTips.String(),
	}
	if baseFee != nil {
		dbBlock.BaseFee = baseFee.String()
	}

	// --- 5. 统一保存到数据库 (Repository 必须已支持 5 个参数) ---
	if err := w.Repo.SaveBlock(dbBlock, dbTxs, dbWithdrawals, dbDeposits, dbTokenTransfers, dbLogs); err != nil {
		return err
	}

	// --- 6. 派发地址余额更新任务 ---
	if len(activeAddresses) > 0 {
		w.dispatchBalanceJob(ctx, activeAddresses, height)
	}

	// --- 实时推送逻辑 ---
	uiData := w.prepareBlockNotify(ctx,dbBlock)
	msg := map[string]interface{}{
		"type": "NEW_BLOCK",
		"data": uiData,
	}

	block_payload, _ := json.Marshal(msg)
	channel := fmt.Sprintf("chainscan:evm:ws:global:blocks:%d", w.Config.ID)
	redis.RDB.Publish(ctx, channel, block_payload)

	// 获取本块总交易数
	txCount := len(block.Transactions())

	if txCount > 0 {
		// 构造全网通知对象
		globalNotification := map[string]interface{}{
			"type":  "NEW_TX_COUNT",
			"count": txCount, // 整个区块里有多少笔交易
			"block": height,
		}

		tx_payload, _ := json.Marshal(globalNotification)

		// 发布到全网频道 (Global Channel)
		// 频道格式：chainscan:evm:ws:global:txs:ID
		channel := fmt.Sprintf("chainscan:evm:ws:global:txs:%d", w.Config.ID)
		redis.RDB.Publish(ctx, channel, tx_payload)
	}

	for addr, count := range addrChangeCount {
		notification := map[string]interface{}{
			"type":  "NEW_TX_COUNT",
			"count": count, // 增量：这个块里有几笔
			"block": height,
		}

		address_tx_payload, _ := json.Marshal(notification)
		channel := fmt.Sprintf("chainscan:evm:ws:addr:%s", addr)
		redis.RDB.Publish(ctx, channel, address_tx_payload)
	}

	return nil
}

// 派发内部交易 Trace 任务
func (w *EVMWorker) dispatchTraceJob(ctx context.Context, hash string, height uint64, ts int64,status int) {
	job := TraceJob{
		ChainID: w.Config.ID,
		Hash:    hash,
		Height:  height,
		Time:    ts,
		TxStatus: status, // 存入主交易状态
	}
	jobJSON, _ := json.Marshal(job)
	// 格式: chainscan:evm:trace:ID
	key := fmt.Sprintf("chainscan:evm:trace:%d", w.Config.ID)
	redis.RDB.RPush(ctx, key, jobJSON)
}

// 派发地址更新任务
func (w *EVMWorker) dispatchBalanceJob(ctx context.Context, addrMap map[string]bool, height uint64) {
	if len(addrMap) == 0 {
		return
	}

	var tasks []interface{}
	for addr := range addrMap {
		// 构造带高度的任务结构
		task := struct {
			Addr  string `json:"addr"`
			Block uint64 `json:"block"`
		}{
			Addr:  strings.ToLower(addr),
			Block: height,
		}

		// 序列化为 JSON 字符串
		taskJSON, err := json.Marshal(task)
		if err != nil {
			continue
		}
		tasks = append(tasks, string(taskJSON))
	}

	// 格式: chainscan:evm:balance:ID
	key := fmt.Sprintf("chainscan:evm:balance:%d", w.Config.ID)

	// 批量存入 Redis Set
	if len(tasks) > 0 {
		redis.RDB.SAdd(ctx, key, tasks...)
	}
}

// 增加 isNFT 参数，由扫描日志时传入
func (w *EVMWorker) ensureTokenExists(ctx context.Context, client *ethclient.Client, address string, isNFT bool) {
	if exists := w.Repo.CheckTokenExists(w.Config.ID, address); exists {
		return
	}

	name, _ := w.callContractString(ctx, client, address, "0x06fdde03")
	symbol, _ := w.callContractString(ctx, client, address, "0x95d89b41")
	
	tokenType := "ERC20"
	decimals := uint8(18) // 默认 18

	if isNFT {
		tokenType = "ERC721"
		decimals = 0 // NFT 固定为 0
	} else {
		// 只有非 NFT 才去尝试获取精度，如果获取失败则默认 18
		d, err := w.callContractUint8(ctx, client, address, "0x313ce567")
		if err == nil {
			decimals = d
		}
	}

	totalSupply, _ := w.callContractBigInt(ctx, client, address, "0x18160ddd")

	newToken := model.Token{
		ChainID:     w.Config.ID,
		Address:     address,
		Name:        name,
		Symbol:      symbol,
		Decimals:    int(decimals),
		TotalSupply: totalSupply.String(),
		Type:        tokenType,
		UpdatedAt:   time.Now(),
	}

	w.Repo.SaveToken(w.Config.ID, newToken)
	redis.RDB.Del(ctx, fmt.Sprintf("chainscan:identity:%d:%s", w.Config.ID, address))

}

// callContractString 处理返回 string 类型的合约方法 (name, symbol)
func (w *EVMWorker) callContractString(ctx context.Context, client *ethclient.Client, contractAddr string, methodID string) (string, error) {
	to := common.HexToAddress(contractAddr)
	// 将 0x 字符串转为 []byte
	data := common.FromHex(methodID)

	msg := ethereum.CallMsg{To: &to, Data: data}
	result, err := client.CallContract(ctx, msg, nil)
	if err != nil || len(result) < 64 {
		return "", err
	}

	// ABI String 解析逻辑 (跳过偏移量和长度)
	length := new(big.Int).SetBytes(result[32:64]).Int64()
	if int(length)+64 > len(result) {
		length = int64(len(result) - 64)
	}
	return strings.Trim(string(result[64:64+length]), "\x00"), nil
}

// callContractUint8 处理返回 uint8 类型的合约方法 (decimals)
func (w *EVMWorker) callContractUint8(ctx context.Context, client *ethclient.Client, contractAddr string, methodID string) (uint8, error) {
	to := common.HexToAddress(contractAddr)
	data := common.FromHex(methodID)
	msg := ethereum.CallMsg{To: &to, Data: data}
	result, err := client.CallContract(ctx, msg, nil)
	if err != nil || len(result) == 0 {
		return 18, err // 失败默认返回 18 精度
	}
	return uint8(new(big.Int).SetBytes(result).Uint64()), nil
}

// callContractBigInt 处理返回 uint256 类型的合约方法 (totalSupply)
func (w *EVMWorker) callContractBigInt(ctx context.Context, client *ethclient.Client, contractAddr string, methodID string) (*big.Int, error) {
	to := common.HexToAddress(contractAddr)
	data := common.FromHex(methodID)
	msg := ethereum.CallMsg{To: &to, Data: data}
	result, err := client.CallContract(ctx, msg, nil)
	if err != nil {
		return big.NewInt(0), err
	}
	return new(big.Int).SetBytes(result), nil
}

func (w *EVMWorker) callContractBool(ctx context.Context, client *ethclient.Client, contractAddr string, methodID string, interfaceID string) (bool, error) {
	// 构造参数：supportsInterface(interfaceId)
	// data = methodID (4bytes) + interfaceID (32bytes right padded)
	data := common.FromHex(methodID)
	// 接口 ID 需要左对齐后补齐到 32 字节
	param := common.HexToHash(interfaceID)
	data = append(data, param.Bytes()...)

	to := common.HexToAddress(contractAddr)
	msg := ethereum.CallMsg{To: &to, Data: data}
	result, err := client.CallContract(ctx, msg, nil)
	if err != nil || len(result) == 0 {
		return false, err
	}

	// 返回 0x0...01 代表 true
	return result[len(result)-1] == 1, nil
}

// dispatchTokenBalanceJob 将待更新的代币余额任务推送到 Redis
func (w *EVMWorker) dispatchTokenBalanceJob(ctx context.Context, tokenAddr string, logItem *types.Log) {
	// 只有标准的 ERC20 Transfer 才有 3 个 Topics (Event ID, From, To)
	if len(logItem.Topics) < 3 {
		return
	}

	// 解析 From 和 To (Topic 1 和 Topic 2)
	from := strings.ToLower(common.HexToAddress(logItem.Topics[1].Hex()).Hex())
	to := strings.ToLower(common.HexToAddress(logItem.Topics[2].Hex()).Hex())

	// 构造 Redis Key (使用之前确定的规范命名空间)
	// 格式: chainscan:evm:token_balance:ID
	redisKey := fmt.Sprintf("chainscan:evm:token_balance:%d", w.Config.ID)

	// 存入 Redis 集合 (SAdd 自动去重)
	// 存储内容格式: "Token地址:用户地址"
	redis.RDB.SAdd(ctx, redisKey, fmt.Sprintf("%s:%s", tokenAddr, from))
	redis.RDB.SAdd(ctx, redisKey, fmt.Sprintf("%s:%s", tokenAddr, to))
}

// dispatchBalanceStateJob 派发余额变动分析任务
func (w *EVMWorker) dispatchBalanceStateJob(ctx context.Context, hash string, height uint64, timestamp int64) {
	job := TraceJob{ // 确保此处的 TraceJob 结构体在包内可见
		Hash:    hash,
		ChainID: w.Config.ID,
		Height:  height,
		Time:    timestamp,
	}
	val, _ := json.Marshal(job)

	// 使用我们之前约定的 Redis Key
	key := fmt.Sprintf("chainscan:evm:balance_state:%d", w.Config.ID)

	if err := redis.RDB.RPush(ctx, key, val).Err(); err != nil {
		log.Printf("[%d] 派发 BalanceState 任务失败: %v", w.Config.ID, err)
	}
}

// prepareBlockNotify 将数据库模型转换为前端 UI 专用的响应格式
func (w *EVMWorker) prepareBlockNotify(ctx context.Context,dbBlock *model.Block) *BlockUIResponse {
	
	// 1. 获取 Miner 身份（只读 Redis 缓存，绝不查库）
	minerAddr := strings.ToLower(dbBlock.Miner)
	cacheKey := fmt.Sprintf("chainscan:identity:%d:%s", w.Config.ID, minerAddr)
	
	// 默认身份：普通地址
	minerIdentity := model.AddressIdentity{
		Address: common.HexToAddress(minerAddr).Hex(),
		Type:    "address",
	}

	// 尝试从 Redis 拿（如果之前 API 请求过或者 BalanceWorker 跑过，这里就有值）
	if val, err := redis.RDB.Get(ctx, cacheKey).Result(); err == nil && val != "" {
		json.Unmarshal([]byte(val), &minerIdentity)
	}

	
	// 1. 计算区块利用率 (Utilization)
	// 将字符串类型的 GasUsed 和 GasLimit 转换为浮点数进行计算
	used, _ := strconv.ParseFloat(dbBlock.GasUsed, 64)
	limit, _ := strconv.ParseFloat(dbBlock.GasLimit, 64)



	utilization := 0.0
	if limit > 0 {
		utilization = (used / limit) * 100
	}

	// 2. 格式化金额 (使用 18 位精度转为 ETH/pETH)
	// 假设 w.formatWei 是你之前实现的无损精度转换函数
	burntFeesFormatted := w.formatWei(dbBlock.BurntFees, 18)
	rewardFormatted := w.formatWei(dbBlock.BlockReward, 18)

	// 3. 格式化 Base Fee (使用 9 位精度转为 Gwei)
	// 按照你之前的需求，BaseFee 通常显示为 "0.000000007 Gwei"
	baseFeeGwei := w.formatWei(dbBlock.BaseFee, 9)

	// 4. 构造最终返回给前端的结构体
	return &BlockUIResponse{
		Height:          dbBlock.Height,
		Timestamp:       dbBlock.Timestamp.Unix(), // 关键：传 Unix 时间戳，让前端算 Age
		Size:            dbBlock.Size,
		Miner:       	 minerIdentity, // 这里现在是一个对象了
		TxCount:         dbBlock.TxCount,
		GasUsed:         dbBlock.GasUsed,
		GasLimit:        dbBlock.GasLimit,
		GasTargetChange: dbBlock.GasTargetChange,
		Utilization:     fmt.Sprintf("%.2f%%", utilization), // 格式化为 "0.00%"
		BurntFees:       burntFeesFormatted,
		Reward:          rewardFormatted,
		BaseFee:         baseFeeGwei + " Gwei",
		Symbol:          w.Config.Symbol, // 从配置读取，如 "pETH"
	}
}

func (w *EVMWorker) formatGwei(weiStr string) string {
	bi, ok := new(big.Int).SetString(weiStr, 10)
	if !ok || bi.Sign() == 0 {
		return "0"
	}
	// 转换逻辑：bi / 10^9
	// 你也可以复用 formatWei(weiStr, 9)
	return w.formatWei(weiStr, 9)
}
func (w *EVMWorker) formatWei(weiStr string, decimals int) string {
	if weiStr == "" || weiStr == "0" {
		return "0"
	}

	// 处理负号
	isNegative := false
	if strings.HasPrefix(weiStr, "-") {
		isNegative = true
		weiStr = strings.TrimPrefix(weiStr, "-")
	}

	// 补足长度，确保长度至少大于 decimals
	for len(weiStr) <= decimals {
		weiStr = "0" + weiStr
	}

	// 插入小数点
	splitPos := len(weiStr) - decimals
	whole := weiStr[:splitPos]
	fraction := weiStr[splitPos:]

	// 去除末尾多余的 0，但保留至少一位 (例如 1.1000 -> 1.1)
	fraction = strings.TrimSuffix(fraction, "0")

	result := ""
	if fraction == "" {
		result = whole
	} else {
		result = whole + "." + fraction
	}

	if isNegative {
		return "-" + result
	}
	return result
}
