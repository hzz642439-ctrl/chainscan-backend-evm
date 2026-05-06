package evm

import (
	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/internal/common/redis"
	"chainscan-backend-evm/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"gorm.io/gorm"
)

// Service 负责业务逻辑处理
type Service struct {
	repo        *blockchain.Repository
	verifierURL string // <--- 添加这个字段，用于存放从配置文件读取的 Rust 验证器地址
}
type txQueryResult struct {
	model.Transaction
	HasToken bool `gorm:"column:has_token"`
}


func NewService(repo *blockchain.Repository, verifierURL string) *Service {
	return &Service{repo: repo,
		verifierURL: verifierURL, // <--- 在这里赋值
	}
}

type BlockResponse struct {
	Height          uint64                `json:"height"`
	Age             string                `json:"age"`
	Timestamp       int64                 `json:"timestamp"`
	Size            uint64                `json:"size"`
	Miner           model.AddressIdentity `json:"miner"`
	TxCount         int                   `json:"tx_count"`
	GasUsed         string                `json:"gas_used"`
	GasLimit        string                `json:"gas_limit"`
	GasTargetChange float64               `json:"gas_targetchange"`
	Utilization     string                `json:"utilization"`
	BurntFees       string                `json:"burnt_fees"`
	Reward          string                `json:"reward"`
	BaseFee         string                `json:"base_fee"`
	Symbol          string                `json:"symbol"`
}

type PendingTxResponse struct {
	Hash   string                `json:"hash"`
	Time   int64                 `json:"time"`
	Type   string                `json:"type"` // 新增：Coin Transfer / Contract Call 等
	From   model.AddressIdentity `json:"from"`
	To     model.AddressIdentity `json:"to"`
	Value  string                `json:"value"`
	Fee    string                `json:"fee"` // 统一显示：Max Fee (ETH)
	Method string                `json:"method"`
}

type BlockOverviewResponse struct {
	LatestBlcok  uint64 `json:"latest"`
	TotalReward  string `json:"total_reward"`
	Avgblocktime string `json:"avg_block_time"`
	Network_util string `json:"network_util"`
	Decimals     int    `json:"decimals"`
	Symbol       string `json:"symbol"`
}

type TxListResponse struct {
	Hash        string                `json:"hash"`
	Age         string                `json:"age"`
	Timestamp   int64                 `json:"timestamp"`
	TxType      uint8                 `json:"tx_type"`
	Method      string                `json:"method"`
	BlockHeight uint64                `json:"block_height"`
	From        model.AddressIdentity `json:"from"`
	To          model.AddressIdentity `json:"to"`
	Value       string                `json:"value"`
	TxnFee      string                `json:"txn_fee"`
	Status      int                   `json:"status"`
	DisplayType string                `json:"display_type"`
}

type TxOverviewResponse struct {
	TotalTxs   int64  `json:"total_txs"`
	PendingTxs int    `json:"pending_txs"`
	TotalFees  string `json:"total_fees"`
	AvgFees    string `json:"avg_fees"`
}

type InternalTxResponse struct {
	ParentHash  string                `json:"parent_hash"`
	Type        string                `json:"type"`
	BlockHeight uint64                `json:"block_height"`
	Age         string                `json:"age"`
	Timestamp   int64                 `json:"timestamp"`
	From        model.AddressIdentity `json:"from"`
	To          model.AddressIdentity `json:"to"`
	Value       string                `json:"value"`
	Symbol      string                `json:"symbol"`
	Status      int                   `json:"status"`
}
type AddressResponse struct {
	Rank    int                   `json:"rank"`
	Address model.AddressIdentity `json:"address"`
	Balance string                `json:"balance"`
	TxCount uint64                `json:"tx_count"`
}

type ContractListResponse struct {
	Contract string `json:"contract"` // 确保首字母大写 C，且名字叫 Contract
	Balance  string `json:"balance"`
	Txs      uint64 `json:"txs"`
	Compiler string `json:"compiler"`
	Settings string `json:"settings"`
	Verified string `json:"verified"`
	License  string `json:"license"`
}



type DepositResponse struct {
	Hash           string                `json:"hash"`
	Timestamp      int64               `json:"timestamp"` // 格式化后的时间
	BlockHeight    uint64                `json:"block"`
	Value          string                `json:"value"` // 带单位的金额
	DepositAddress model.AddressIdentity `json:"from"`
	PublicKey      string                `json:"public_key"`
	Signature      string                `json:"signature"`
	Status         int                   `json:"status"`
}

type WithdrawalResponse struct {
	Index          uint64                `json:"index"`
	ValidatorIndex uint64                `json:"validator_index"`
	BlockHeight    uint64                `json:"block"`
	ToAddress      model.AddressIdentity `json:"to"`
	Timestamp      int64                `json:"timestamp"`
	Value          string                `json:"value"`
}

type BlockTxResponse struct {
	Hash   string                `json:"hash"`
	Block  uint64                `json:"block"`
	Time   int64                 `json:"time"`   // Unix 时间戳
	Type   string                `json:"type"`   // Coin Transfer / Contract Call
	Method string                `json:"method"` // 函数方法名
	From   model.AddressIdentity `json:"from"`
	To     model.AddressIdentity `json:"to"`
	Value  string                `json:"value"`  // 格式化后的 ETH 金额
	Fee    string                `json:"fee"`    // 格式化后的手续费 (GasUsed * GasPrice)
	Status int                   `json:"status"` // 1:成功, 0:失败
}

type WithdrawalPageData struct {
	TotalAmount string               `json:"total_amount"` // 24h或历史总额
	List        []WithdrawalResponse `json:"list"`         // 格式化后的列表
}

type HomePageStatsResponse struct {
	// 基础统计 (之前已有的)
	TotalBlocks    int64 `json:"total_blocks"`
	TotalTxns      int64 `json:"total_txns"`
	TotalAddresses int64 `json:"total_addresses"`

	// 24h 统计 (新增)
	DailyTxVolume int64   `json:"daily_tx_volume"` // 24h 交易量
	TxGrowthPct   float64 `json:"tx_growth_pct"`   // 交易增长百分比

	BlockGrowthPct float64 `json:"block_growth_pct"` // 区块增长百分比

	// 实时指标
	AvgBlockTime float64 `json:"avg_block_time"` // 平均出块时间 (秒)
	BaseFeeGwei  string  `json:"base_fee_gwei"`  // 基础费用 (Gwei)
}

type AddressIdentity struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`   // 代币名或合约名
	Symbol  string `json:"symbol,omitempty"` // 仅代币有
	Type    string `json:"type"`             // "token", "contract", "address"
}


func (s *Service) getChainContext(chainID int) (*gorm.DB, model.ChainConfig, error) {
	var cfg model.ChainConfig
	if err := database.Mgr.MainDB.First(&cfg, chainID).Error; err != nil {
		return nil, cfg, fmt.Errorf("获取链配置失败:%v", err)
	}
	seriesDB, err := database.Mgr.GetDB(cfg.ChainSeries)
	if err != nil {
		return nil, cfg, fmt.Errorf("获取系列库连接失败:%v", err)
	}
	return seriesDB, cfg, nil

}

func (s *Service) formatWei(weiStr string, decimals int) string {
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

func (s *Service) formatGWei(val string) string {
	if val == "" || val == "0" {
		return "0"
	}
	f := new(big.Float)
	f.SetString(val)
	res := new(big.Float).Quo(f, big.NewFloat(1000000000))
	return res.Text('f', 9) + "Gwei"
}
func formatAge(t time.Time) string {
	duration := time.Since(t)
	if duration.Seconds() < 60 {
		return fmt.Sprintf("%.0f secs ago", duration.Seconds())
	}
	return fmt.Sprintf("%.0f mins ago", duration.Minutes())
}
func (s *Service) formatGweiToEth(gweiStr string) string {
	f, _ := new(big.Float).SetString(gweiStr)
	div := big.NewFloat(1000000000) // 10^9
	res := new(big.Float).Quo(f, div)
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.8f", res), "0"), ".")
}

// hexToBigInt 将十六进制字符串（带或不带0x）转为 big.Int
func hexToBigInt(hexStr string) *big.Int {
	val := new(big.Int)
	// 去掉可能存在的 0x 前缀
	cleanHex := strings.TrimPrefix(hexStr, "0x")
	// 按 16 进制解析
	val.SetString(cleanHex, 16)
	return val
}

func (s *Service) GetFormattedBlockList(chainID int, page, size int) ([]BlockResponse, int64, error) {
	//统一获取链配置和对应的物理库连接
	seriesDB, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}

	repo := blockchain.NewRepository(seriesDB)

	blocks, total, err := repo.GetBlocks(chainID, page, size)

	if err != nil {
		return nil, 0, err
	}
	var minerAddrs []string
	for _, b := range blocks {
		minerAddrs = append(minerAddrs, b.Miner)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, minerAddrs)

	var resp []BlockResponse
	for _, b := range blocks {
		used, _ := new(big.Float).SetString(b.GasUsed)
		limit, _ := new(big.Float).SetString(b.GasLimit)
		util := new(big.Float).Quo(used, limit)
		utilParcent := new(big.Float).Mul(util, big.NewFloat(100))
		minerIdentity := identities[strings.ToLower(b.Miner)]

		item := BlockResponse{
			Height:          b.Height,
			Age:             formatAge(b.Timestamp),
			Timestamp:       b.Timestamp.Unix(),
			TxCount:         b.TxCount,
			Miner:           minerIdentity,
			GasUsed:         b.GasUsed,
			GasLimit:        b.GasLimit,
			GasTargetChange: b.GasTargetChange,
			Utilization:     fmt.Sprintf("%.2f%%", utilParcent),
			BurntFees:       s.formatWei(b.BurntFees, cfg.Decimals),
			Reward:          s.formatWei(b.BlockReward, cfg.Decimals),
			BaseFee:         s.formatGWei(b.BaseFee),
			Size:            b.Size,
			Symbol:          cfg.Symbol,
		}
		resp = append(resp, item)
	}
	return resp, total, nil

}

// GetBlockList 业务逻辑：获取区块列表并可以进行一些数据加工（如格式化）
func (s *Service) GetBlockList(chainID int, page, size int) ([]model.Block, int64, error) {
	// 调用 Repository 获取原始数据
	blocks, total, err := s.repo.GetBlocks(chainID, page, size)
	if err != nil {
		return nil, 0, err
	}

	// 这里未来可以添加业务逻辑，比如：
	// 1. 缓存处理
	// 2. 这里的数值单位转换（Wei 转 ETH）

	return blocks, total, nil
}

func (s *Service) GetChainOverview(chainID int) (*BlockOverviewResponse, error) {
	seriesDB, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	// 2. 获取总奖励 (SUM block_reward)
	// 使用 COALESCE 处理空表情况，防止返回 null 导致报错
	repo := blockchain.NewRepository(seriesDB)

	latest, totalReward, avgTime, utilPercent, err := repo.GetBlockStats(chainID)
	if err != nil {
		return nil, err
	}

	// tps :=0.0
	// if avgTime >0{
	// 	tps = float64(latestBlock.TxCount) / avgTime
	// }

	return &BlockOverviewResponse{
		LatestBlcok:  latest,
		TotalReward:  totalReward,
		Avgblocktime: fmt.Sprintf("%.2fs", avgTime),
		Network_util: fmt.Sprintf("%.2f%%", utilPercent),
		Decimals:     cfg.Decimals,
		Symbol:       cfg.Symbol,
	}, nil
}

func (s *Service) GetTransactionList(chainID int, page, size int) ([]TxListResponse, int64, error) {
	// 1. 获取上下文和物理库连接
	seriesDB, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(seriesDB)

	// 2. 从数据库获取原始交易分页列表和总数
	txs, total, err := repo.GetTransactionsList(chainID, page, size)
	if err != nil {
		return nil, 0, err
	}

	// 3. 【性能优化】批量查询本页交易是否包含代币转账
	// 这样可以避免在循环里写 SQL
	hashes := make([]string, len(txs))
	for i, t := range txs {
		hashes[i] = t.Hash
	}
	tokenFlagMap, _ := repo.CheckHasTokenTransfers(chainID, hashes)
	var allAddrs []string
	for _, t := range txs {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	// 统一调用一次识别函数
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []TxListResponse
	for _, t := range txs {
		// 计算手续费: GasUsed * GasPrice
		gasPrice, _ := new(big.Int).SetString(t.GasPrice, 10)
		feeWei := new(big.Int).Mul(big.NewInt(int64(t.GasUsed)), gasPrice)

		// --- 核心逻辑：业务类型判定 (DisplayType) ---
		displayType := "Transaction" // 兜底
		if t.ToAddress == "" {
			displayType = "Contract Creation"
		} else if tokenFlagMap[t.Hash] {
			displayType = "Token Transfer"
		} else if t.InputData == "0x" || t.InputData == "" {
			if t.Value != "0" {
				displayType = "Coin Transfer"
			}
		} else {
			displayType = "Contract Call"
		}

		// 处理 To 地址（合约创建时为空）

		fromID := identities[strings.ToLower(t.FromAddress)]
		var toID model.AddressIdentity
		if t.ToAddress == "" {
			// 【关键】合约创建：手动构造一个展示身份
			toID = model.AddressIdentity{
				Type:    "",
				Address: "", // 或者你可以根据 Receipt 填入新生成的合约地址
			}
		} else {
			toID = identities[strings.ToLower(t.ToAddress)]
		}

		resp = append(resp, TxListResponse{
			Hash:        t.Hash,
			Age:         formatAge(t.Timestamp),
			Timestamp:   t.Timestamp.Unix(),
			TxType:      t.TxType,
			DisplayType: displayType,
			Method:      t.Method,
			BlockHeight: t.BlockHeight,
			From:        fromID,
			To:          toID,
			Value:       s.formatWei(t.Value, cfg.Decimals),
			TxnFee:      s.formatWei(feeWei.String(), cfg.Decimals),
			Status:      t.Status,
		})
	}

	return resp, total, nil
}

func (s *Service) GetPendingTransactionList(chainID int, page, pageSize int) ([]PendingTxResponse, int64, error) {
	_, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	client, _ := ethclient.Dial(cfg.RPC)
	defer client.Close()

	// 1. 从节点获取原始数据
	var rawBlock map[string]interface{}
	err = client.Client().CallContext(context.Background(), &rawBlock, "eth_getBlockByNumber", "pending", true)
	if err != nil {
		return nil, 0, fmt.Errorf("RPC 错误: %v", err)
	}

	if rawBlock == nil || rawBlock["transactions"] == nil {
		return []PendingTxResponse{}, 0, nil
	}

	// 2. 安全断言交易列表
	rawTxs, ok := rawBlock["transactions"].([]interface{})
	if !ok {
		return []PendingTxResponse{}, 0, nil
	}

	total := int64(len(rawTxs))

	// 3. 内存分页
	start := (page - 1) * pageSize
	if start >= int(total) {
		return []PendingTxResponse{}, total, nil
	}
	end := start + pageSize
	if end > int(total) {
		end = int(total)
	}
	pagedRaw := rawTxs[start:end]

	// 4. 收集地址并批量识别
	var pageAddrs []string
	for _, itx := range pagedRaw {
		tx := itx.(map[string]interface{})
		if f, ok := tx["from"].(string); ok {
			pageAddrs = append(pageAddrs, f)
		}
		if t, ok := tx["to"].(string); ok {
			pageAddrs = append(pageAddrs, t)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, pageAddrs)

	// 5. 组装返回
	// 2. 解析并转换
	var resp []PendingTxResponse
	for _, itx := range pagedRaw {
		tx := itx.(map[string]interface{})

		// --- A. 提取原始字段 (注意 RPC 返回的 Key 通常是这些) ---
		hash := fmt.Sprint(tx["hash"])
		fromAddr := fmt.Sprint(tx["from"])
		toAddr := fmt.Sprint(tx["to"])
		if toAddr == "<nil>" {
			toAddr = ""
		}

		inputHex := fmt.Sprint(tx["input"])
		valHex := fmt.Sprint(tx["value"])

		// 关键：从 "gas" 字段拿 Limit，从 "gasPrice" 字段拿单价
		gasLimitHex := fmt.Sprint(tx["gas"])
		gasPriceHex := fmt.Sprint(tx["gasPrice"])

		// --- B. 逻辑计算 ---
		biValue := hexToBigInt(valHex)
		biLimit := hexToBigInt(gasLimitHex)
		biPrice := hexToBigInt(gasPriceHex)

		// 计算 Max Fee = Limit * Price (Wei)
		biMaxFee := new(big.Int).Mul(biLimit, biPrice)

		// --- C. 判定交易类型 (Type) ---
		txType := "Contract Call"
		if toAddr == "" {
			txType = "Contract Creation"
		} else if inputHex == "0x" || inputHex == "" {
			txType = "Coin Transfer"
		}

		resp = append(resp, PendingTxResponse{
			Hash:   hash,
			Time:   time.Now().Unix(),
			Type:   txType, // 填充类型
			From:   identities[strings.ToLower(fromAddr)],
			To:     s.handleToIdentity(toAddr, identities),
			Value:  s.formatWei(biValue.String(), cfg.Decimals),
			Fee:    s.formatWei(biMaxFee.String(), cfg.Decimals), // 统一返回 ETH 单位的最高手续费
			Method: ParseMethod(inputHex, toAddr),
		})
	}

	return resp, total, nil

}

// 辅助方法：处理 To 地址的身份识别
func (s *Service) handleToIdentity(toAddr string, identities map[string]model.AddressIdentity) model.AddressIdentity {
	if toAddr == "" || toAddr == "0x" {
		return model.AddressIdentity{Name: "Contract Creation", Type: "contract"}
	}
	return identities[strings.ToLower(toAddr)]
}

func (s *Service) GetTransactionOverview(chainID int) (*TxOverviewResponse, error) {
	seriesDB, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	repo := blockchain.NewRepository(seriesDB)
	totalTxs, totalFeeWei, err := repo.GetTxStats(chainID)
	if err != nil {
		return nil, err
	}

	avgFee := "0"
	if totalTxs > 0 {
		fTotalFee, _ := new(big.Float).SetString(totalFeeWei)
		fTotalTxs := new(big.Float).SetInt64(totalTxs)
		fAvg := new(big.Float).Quo(fTotalFee, fTotalTxs)
		avgFee = s.formatWei(fAvg.Text('f', 0), cfg.Decimals)
	}
	pendingCount := s.getPendingCount(cfg.RPC)
	return &TxOverviewResponse{
		TotalTxs:   totalTxs,
		PendingTxs: pendingCount,
		TotalFees:  s.formatWei(totalFeeWei, cfg.Decimals),
		AvgFees:    avgFee,
	}, nil
}

func (s *Service) getPendingCount(rpcURL string) int {
	client, err := ethclient.Dial(rpcURL)
	if err != nil {
		return 0
	}
	defer client.Close()

	count, err := client.PendingTransactionCount(context.Background())
	if err != nil {
		return 0
	}
	return int(count)
}

func (s *Service) GetInternalTxList(chainID int, page, size int) ([]InternalTxResponse, int64, error) {
	seriesDB, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(seriesDB)

	dbList, total, err := repo.GetInternalTxsList(chainID, page, size)
	if err != nil {
		return nil, 0, err
	}
	var allAddrs []string
	for _, t := range dbList {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)
	var resp []InternalTxResponse
	for _, itx := range dbList {
		fromID := identities[strings.ToLower(itx.FromAddress)]
		toID := identities[strings.ToLower(itx.ToAddress)]
		resp = append(resp, InternalTxResponse{
			ParentHash:  itx.ParentHash,
			Type:        itx.Type,
			BlockHeight: itx.BlockHeight,
			Age:         formatAge(itx.Timestamp),
			Timestamp:   itx.Timestamp.Unix(),
			From:        fromID,
			To:          toID,
			Status:      itx.Status,
			Value:       s.formatWei(itx.Value, cfg.Decimals),
			Symbol:      cfg.Symbol,
		})
	}
	return resp, total, nil

}

func (s *Service) GetTopAccounts(chainID int, page, size int) ([]AddressResponse, int64, error) {
	seriesDB, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(seriesDB)

	dbList, total, _ := repo.GetTopAccounts(chainID, page, size)
	var allAddrs []string
	for _, a := range dbList {
		allAddrs = append(allAddrs, a.Address)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)
	var resp []AddressResponse
	for i, addr := range dbList {
		addressID := identities[strings.ToLower(addr.Address)]

		resp = append(resp, AddressResponse{
			Rank:    (page-1)*size + i + 1,
			Address: addressID,
			Balance: s.formatWei(addr.Balance, cfg.Decimals),
			TxCount: addr.TxCount,
		})
	}
	return resp, total, nil
}

func (s *Service) GetDepositList(chainID int, page, size int) ([]DepositResponse, int64, error) {
	db, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	dbList, total, err := repo.GetDeposits(chainID, page, size)
	if err != nil {
		return nil, 0, err
	}
	var allAddrs []string
	for _, a := range dbList {
		allAddrs = append(allAddrs, a.DepositAddress)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []DepositResponse
	for _, d := range dbList {
		depositAddrsID := identities[strings.ToLower(d.DepositAddress)]

		resp = append(resp, DepositResponse{
			Hash:           d.Hash,
			Timestamp:      d.Timestamp.Unix(),
			BlockHeight:    d.BlockHeight,
			Value:          s.formatWei(d.Value, cfg.Decimals) + "" + cfg.Symbol,
			DepositAddress: depositAddrsID,
			PublicKey:      d.PublicKey,
			Status:         d.Status,
			Signature:      d.Signature,
		})
	}
	return resp, total, nil

}

func (s *Service) GetWithdrawalList(chainID int, page, size int) (*WithdrawalPageData, int64, error) {
	db, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 调用 Repository 拿原始数据
	dbList, total, totalAmtRaw, err := repo.GetWithdrawals(chainID, page, size)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, a := range dbList {
		allAddrs = append(allAddrs, a.ToAddress)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	// 2. 格式化列表
	var listResp []WithdrawalResponse
	for _, w := range dbList {
		toAddrsID := identities[strings.ToLower(w.ToAddress)]
		listResp = append(listResp, WithdrawalResponse{
			Index:          w.Index,
			ValidatorIndex: w.ValidatorIndex,
			BlockHeight:    w.BlockHeight,
			ToAddress:      toAddrsID, // Checksum 格式
			Timestamp:      w.Timestamp.Unix(),
			Value:          s.formatGweiToEth(w.Value) + " " + cfg.Symbol,
		})
	}

	// 3. 构造返回结构
	return &WithdrawalPageData{
		TotalAmount: s.formatGweiToEth(totalAmtRaw) + " " + cfg.Symbol,
		List:        listResp,
	}, total, nil

}

func (s *Service) GetSearchSuggestions(chainID int, query string) ([]SearchSuggestionItem, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}

	q := strings.TrimSpace(query)
	var suggestions []SearchSuggestionItem
	var b model.Block
	// 1. 如果是纯数字 -> 联想为区块高度
	if isNumeric(q) {
		suggestions = append(suggestions, SearchSuggestionItem{
			Type:     "block",
			Label:    "" + q,
			SubLabel: b.Hash,
			Target:   q,
		})
		return suggestions, nil
	}

	// 2. 如果是 66 位 (0x开头) -> 判定是交易 Hash 还是区块 Hash
	if len(q) == 66 && strings.HasPrefix(q, "0x") {
		qLower := strings.ToLower(q)

		// A. 优先查交易表
		var txCount int64
		db.Table(fmt.Sprintf("chain_%d.transactions", chainID)).Where("hash = ?", qLower).Count(&txCount)
		if txCount > 0 {
			suggestions = append(suggestions, SearchSuggestionItem{
				Type:     "transaction",
				Label:    "" + q,
				SubLabel: "",
				Target:   qLower,
			})
			return suggestions, nil
		}

		// B. 没找到交易，则查区块哈希

		err := db.Table(fmt.Sprintf("chain_%d.blocks", chainID)).Where("hash = ?", qLower).First(&b).Error
		if err == nil {
			suggestions = append(suggestions, SearchSuggestionItem{
				Type:     "block",
				Label:    fmt.Sprintf("%d", b.Height),
				SubLabel: b.Hash,
				Target:   fmt.Sprintf("%d", b.Height), // 建议跳高度，路由更友好
			})
			return suggestions, nil
		}
	}

	// 3. 如果是 42 位 (0x开头) -> 判定 Token / Contract / Address
	if len(q) == 42 && strings.HasPrefix(q, "0x") {
		qLower := strings.ToLower(q)

		// A. 检查是否为代币
		var t model.Token
		if err := db.Table(fmt.Sprintf("chain_%d.tokens", chainID)).Where("address = ?", qLower).First(&t).Error; err == nil {
			suggestions = append(suggestions, SearchSuggestionItem{
				Type:     "address",
				Label:    q,
				SubLabel: fmt.Sprintf("%s (%s)", t.Name, t.Symbol),
				Target:   qLower,
			})
			suggestions = append(suggestions, SearchSuggestionItem{
				Type:     "token",
				Label:    fmt.Sprintf("%s (%s)", t.Name, t.Symbol),
				SubLabel: t.Address,
				Target:   t.Address,
			})
			return suggestions, nil
		}
		// 2. 查地址表身份
		var a model.Address
		if err := db.Table(fmt.Sprintf("chain_%d.addresses", chainID)).Where("address = ?", qLower).First(&a).Error; err == nil {
			if a.IsContract {
				suggestions = append(suggestions, SearchSuggestionItem{
					Type: "contract", Label: "" + q, SubLabel: "", Target: qLower,
				})
			} else {
				suggestions = append(suggestions, SearchSuggestionItem{
					Type: "address", Label: "" + q, SubLabel: "", Target: qLower,
				})
			}
			return suggestions, nil
		}
		// C. 兜底为普通地址
		suggestions = append(suggestions, SearchSuggestionItem{
			Type:     "address",
			Label:    q,
			SubLabel: "",
			Target:   qLower,
		})
		return suggestions, nil
	}

	// 4. 如果是短字符串 -> 模糊匹配代币 Symbol 或 Name
	if len(q) >= 2 {
		var tokens []model.Token
		db.Table(fmt.Sprintf("chain_%d.tokens", chainID)).
			Where("symbol ILIKE ? OR name ILIKE ?", q+"%", "%"+q+"%").
			Find(&tokens)

		for _, t := range tokens {
			suggestions = append(suggestions, SearchSuggestionItem{
				Type:     "token",
				Label:    fmt.Sprintf("%s (%s)", t.Name, t.Symbol),
				SubLabel: t.Address,
				Target:   t.Address,
			})
			suggestions = append(suggestions, SearchSuggestionItem{
				Type:     "address",
				Label:    t.Address,
				SubLabel: fmt.Sprintf("%s (%s)", t.Name, t.Symbol),
				Target:   t.Address,
			})
		}
	}

	return suggestions, nil
}

func (s *Service) GetHomePageDetailedStats(chainID int) (*HomePageStatsResponse, error) {
	cacheKey := fmt.Sprintf("chainscan:home_stats:%d", chainID)

	// 1. 尝试读缓存 (建议缓存 1-5 分钟)
	if val, _ := redis.RDB.Get(context.Background(), cacheKey).Result(); val != "" {
		var cached HomePageStatsResponse
		json.Unmarshal([]byte(val), &cached)
		return &cached, nil
	}

	// 2. 查数据库
	data, err := s.repo.GetHomePageDetailedStats(chainID)
	if err != nil {
		return nil, err
	}

	curr := data["current24h"].(struct {
		TxSum    int64
		BlockCnt int64
	})
	prev := data["prev24h"].(struct {
		TxSum    int64
		BlockCnt int64
	})
	avgTime := data["avgTime"].(float64)
	latest := data["latestBlock"].(model.Block)

	// 3. 计算增长百分比函数
	calcGrowth := func(c, p int64) float64 {
		if p == 0 {
			return 0
		}
		return float64(c-p) / float64(p) * 100
	}

	// 4. 组装结果
	// 获取之前做过的总数统计 (TotalBlocks, TotalTxns, TotalAddresses)
	global, _ := s.repo.GetGlobalChainStats(chainID)

	resp := &HomePageStatsResponse{
		TotalBlocks:    global.TotalBlocks,
		TotalTxns:      global.TotalTxns,
		TotalAddresses: global.TotalAddresses,
		DailyTxVolume:  curr.TxSum,
		TxGrowthPct:    calcGrowth(curr.TxSum, prev.TxSum),
		BlockGrowthPct: calcGrowth(curr.BlockCnt, prev.BlockCnt),
		AvgBlockTime:   avgTime,
		BaseFeeGwei:    s.formatWei(latest.BaseFee, 9),
	}

	// 5. 写入缓存
	jsonData, _ := json.Marshal(resp)
	redis.RDB.Set(context.Background(), cacheKey, jsonData, 5*time.Minute)

	return resp, nil
}

// IdentifyAddresses 批量识别地址身份 (带 Redis 缓存增强版)
func (s *Service) IdentifyAddresses(ctx context.Context, chainID int, addrList []string) map[string]model.AddressIdentity {
	resultMap := make(map[string]model.AddressIdentity)
	if len(addrList) == 0 {
		return resultMap
	}

	// 1. 去重并格式化为小写
	uniqueMap := make(map[string]bool)
	var cleanAddrs []string
	for _, a := range addrList {
		low := strings.ToLower(a)
		if low != "" && !uniqueMap[low] {
			uniqueMap[low] = true
			cleanAddrs = append(cleanAddrs, low)
		}
	}

	// 2. 第一关：从 Redis 批量获取 (MGet)
	var redisKeys []string
	for _, a := range cleanAddrs {
		redisKeys = append(redisKeys, fmt.Sprintf("chainscan:identity:%d:%s", chainID, a))
	}

	cachedValues, err := redis.RDB.MGet(ctx, redisKeys...).Result()

	missingAddrs := []string{}
	if err == nil {
		for i, val := range cachedValues {
			addr := cleanAddrs[i]
			if val != nil {
				// 命中缓存
				var identity model.AddressIdentity
				if json.Unmarshal([]byte(val.(string)), &identity) == nil {
					resultMap[addr] = identity
					continue
				}
			}
			// 缓存未命中，加入数据库查询名单
			missingAddrs = append(missingAddrs, addr)
		}
	} else {
		// Redis 异常，全部进库查
		missingAddrs = cleanAddrs
	}

	if len(missingAddrs) == 0 {
		return resultMap
	}

	// 3. 第二关：查数据库 (优先 Token -> 其次 Address)
	dbIdentities := make(map[string]model.AddressIdentity)
	// 初始化默认值 (假设全是普通地址)
	for _, a := range missingAddrs {
		dbIdentities[a] = model.AddressIdentity{
			Address: common.HexToAddress(a).Hex(),
			Type:    "address",
		}
	}

	// A. 批量查 tokens 表 (第一优先级)
	var tokens []model.Token
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)
	s.repo.GetDB().Table(tTable).Where("address IN ?", missingAddrs).Find(&tokens)
	for _, t := range tokens {
		dbIdentities[t.Address] = model.AddressIdentity{
			Address: common.HexToAddress(t.Address).Hex(),
			Name:    t.Name,
			Symbol:  t.Symbol,
			Type:    "token",
		}
	}

	// B. 批量查 addresses 表 (第二优先级)
	// 筛选出那些尚未被标记为 token 的地址，看看是不是 contract
	var remainingAddrs []string
	for _, a := range missingAddrs {
		if dbIdentities[a].Type == "address" {
			remainingAddrs = append(remainingAddrs, a)
		}
	}

	if len(remainingAddrs) > 0 {
		var addrInfos []model.Address
		aTable := fmt.Sprintf("chain_%d.addresses", chainID)
		s.repo.GetDB().Table(aTable).Where("address IN ? AND is_contract = ?", remainingAddrs, true).Find(&addrInfos)
		for _, ai := range addrInfos {
			// 如果是合约，覆盖之前默认的 address 类型
			dbIdentities[ai.Address] = model.AddressIdentity{
				Address: common.HexToAddress(ai.Address).Hex(),
				Name:    "Contract", // 以后可以根据 contracts 表取验证名
				Type:    "contract",
			}
		}
	}

	// 4. 第三关：将新查到的数据写入 Redis (MSet) 并合并结果
	if len(dbIdentities) > 0 {
		pipe := redis.RDB.Pipeline()
		for addr, identity := range dbIdentities {
			resultMap[addr] = identity
			key := fmt.Sprintf("chainscan:identity:%d:%s", chainID, addr)
			val, _ := json.Marshal(identity)
			// 设置缓存 24 小时
			pipe.Set(ctx, key, val, 24*time.Hour)
		}
		pipe.Exec(ctx)
	}

	return resultMap
}
