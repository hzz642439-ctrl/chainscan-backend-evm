package evm

import (
	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/internal/common/redis"
	"chainscan-backend-evm/internal/model"
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strconv"
	"time"

	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

type TxDetailResponse struct {
	Hash         string                `json:"hash"`
	Status       string                `json:"status"`        // Success / Fail
	RevertReason string                `json:"revert_reason"` // 失败原因
	BlockHeight  uint64                `json:"block_height"`
	Timestamp    string                `json:"timestamp"`
	From         model.AddressIdentity `json:"from"`
	To           model.AddressIdentity `json:"to"`
	Value        string                `json:"value"`
	TxnFee       string                `json:"txn_fee"`   // 实际手续费
	GasPrice     string                `json:"gas_price"` // Gwei

	// Gas 使用量及限制
	GasLimit       uint64 `json:"gas_limit"`
	GasUsed        uint64 `json:"gas_used"`
	GasUtilization string `json:"gas_utilization"` // 例如 "51.22%"

	// Gas 费用明细 (Gwei)
	BaseFee        string `json:"base_fee"`
	MaxFee         string `json:"max_fee"`
	MaxPriorityFee string `json:"max_priority_fee"`
	BurntFees      string `json:"burnt_fees"` // 已销毁
	TxType         uint8  `json:"tx_type"`
}

type TxTokenTransferResponse struct {
	Token     string                `json:"token"`    // 代币名称 + 符号，如 "Tether USD (USDT)"
	TokenID   string                `json:"token_id"` // NFT 才有值，否则为空
	From      model.AddressIdentity `json:"from"`
	To        model.AddressIdentity `json:"to"`
	Value     string                `json:"value"`      // 格式化后的金额
	TokenType string                `json:"token_type"` // ERC-20, ERC-721 等
	Method    string                `json:"method"`     // 操作方法，如 "Transfer"
}

type TxInternalTxResponse struct {
	Type     string                `json:"type"`   // CALL, CREATE, etc.
	Status   string                `json:"status"` // Success / Fail
	From     model.AddressIdentity `json:"from"`
	To       model.AddressIdentity `json:"to"`
	Value    string                `json:"value"` // 格式化后的金额 + 符号
	GasLimit uint64                `json:"gas_limit"`
}

type TxLogResponse struct {
	Index   uint                  `json:"index"`
	Address model.AddressIdentity `json:"address"`
	Topics  []string              `json:"topics"`
	Data    string                `json:"data"`
	// 关键修改：由 string 改为 interface{}
	DecodeInputData interface{} `json:"decode_input_data"`
}
type DecodedLogData struct {
	EventName string     `json:"event_name"`
	MethodID  string     `json:"method_id"`
	Call      string     `json:"call"`
	Params    []LogParam `json:"params"`
}

type LogParam struct {
	Name    string      `json:"name"`
	Type    string      `json:"type"`
	Indexed bool        `json:"indexed"`
	Value   interface{} `json:"value"`
}

type AddressTxResponse struct {
	Hash      string                `json:"hash"`
	Time      int64                 `json:"time"`   // Unix 时间戳
	Type      string                `json:"type"`   // 交易类型：Coin Transfer, Contract Call 等
	Method    string                `json:"method"` // 方法名 (Scanner 抓取到的)
	Block     uint64                `json:"block"`
	From      model.AddressIdentity `json:"from"`
	To        model.AddressIdentity `json:"to"`
	Value     string                `json:"value"`
	Fee       string                `json:"fee"`       // 手续费 (GasUsed * GasPrice)
	Direction string                `json:"direction"` // 方向：IN / OUT / SELF
	Status    int                   `json:"status"`    // 1:成功, 0:失败
}

type TxStateResponse struct {
	Type    string                `json:"type"` // Native, ERC-20, ERC-721
	Address model.AddressIdentity `json:"address"`
	Before  string                `json:"before"` // 原生币有值，Token 默认为 "-"
	After   string                `json:"after"`  // 原生币有值，Token 默认为 "-"
	Change  string                `json:"change"`
	Symbol  string                `json:"symbol"`
	TokenID string                `json:"token_id"` // NFT 专用字段
}

type AddressOverviewResponse struct {
	Address          string `json:"address"`
	Balance          string `json:"balance"`        // 原生币余额
	BalanceUSD       string `json:"balance_usd"`    // 余额法币价值
	TokenCount       int64  `json:"token_count"`    // 持有代币种类数
	NetWorth         string `json:"net_worth"`      // 净资产 (目前设为 = BalanceUSD)
	TxCount          uint64 `json:"tx_count"`       // 交易笔数 (由 BalanceWorker 更新)
	TransferCount    uint64 `json:"transfer_count"` // 代币转账笔数 (由 BalanceWorker 更新)
	GasConsumed      uint64 `json:"gas_consumed"`   // 累计消耗 Gas (由 BalanceWorker 更新)
	LastUpdatedBlock uint64 `json:"last_updated_block"`
}

type TokenBalanceScanResult struct {
	TokenAddress string `gorm:"column:token_address"`
	RawBalance   string `gorm:"column:raw_balance"` // 关键：用 string 接收
	Name         string `gorm:"column:name"`
	Symbol       string `gorm:"column:symbol"`
	Decimals     int    `gorm:"column:decimals"`
	TType        string `gorm:"column:t_type"`
}

type AddressTokenTransferResponse struct {
	Token        string                `json:"token"`         // 代币名称 + 符号
	TokenAddress string                `json:"token_address"` // 代币合约地址
	TokenID      string                `json:"token_id"`      // NFT 专用
	Hash         string                `json:"hash"`
	Time         int64                 `json:"time"` // 时间戳
	From         model.AddressIdentity `json:"from"`
	To           model.AddressIdentity `json:"to"`
	Value        string                `json:"value"`      // 格式化后的金额
	TokenType    string                `json:"token_type"` // ERC20/721/1155
	Direction    string                `json:"direction"`  // IN / OUT / SELF
}

type TokenPortfolioHeader struct {
	NetWorth      string `json:"net_worth"`     // 净资产 (USD)
	EthBalance    string `json:"eth_balance"`   // 原生币余额 (ETH)
	EthValueUSD   string `json:"eth_value_usd"` // 原生币价值 (USD)
	TokenCount    int64  `json:"token_count"`   // 持有代币种类总数
	TokenValueUSD string `json:"token_value_usd"`
}

// 底部持仓列表行
type TokenBalanceItem struct {
	Asset           string                `json:"asset"` // 名称 (符号)
	Symbol          string                `json:"symbol"`
	Name            string                `json:"name"`
	TokenType       string                `json:"token_type"` // ERC-20 / ERC-721
	ContractAddress model.AddressIdentity `json:"contract_address"`
	Price           string                `json:"price"`    // 价格 (空)
	Quantity        string                `json:"quantity"` // 持仓数量 (格式化后)
	Value           string                `json:"value"`    // 价值 (空)
}

type TokenPortfolioResponse struct {
	Header []TokenPortfolioHeader `json:"header"`
	List   []TokenBalanceItem     `json:"list"`
}

type AddressBalanceHistoryResponse struct {
	Block   uint64 `json:"block"`
	Hash    string `json:"hash"`
	Time    int64  `json:"time"`    // Unix 时间戳
	Balance string `json:"balance"` // 交易后的余额 (Balance ETH)
	Delta   string `json:"delta"`   // 变动值 (Delta)
}

type BlockDetailResponse struct {
	// 基础信息
	Height     uint64 `json:"height"`
	Hash       string `json:"hash"`
	ParentHash string `json:"parent_hash"`
	Nonce      string `json:"nonce"`
	Status     string `json:"status"` // 已确认 (Confirmed)
	Timestamp  int64  `json:"timestamp"`
	Size       uint64 `json:"size"`

	// 统计信息
	TxCount         int   `json:"tx_count"`
	WithdrawalCount int64 `json:"withdrawal_count"`

	// 验证者与奖励
	Validator    model.AddressIdentity `json:"validator"`     // 验证者地址
	BlockReward  string                `json:"block_reward"`  // 区块奖励 (ETH)
	TotalTips    string                `json:"total_tips"`    // 优先费/小费 (ETH)
	StaticReward string                `json:"static_reward"` // 静态奖励 (A)
	TotalFees    string                `json:"total_fees"`    // 总手续费 (B = 小费 + 销毁)
	BurntFees    string                `json:"burnt_fees"`    // 销毁费用 (ETH)

	// Gas 相关
	GasUsed         string  `json:"gas_used"`
	GasLimit        string  `json:"gas_limit"`
	Utilization     string  `json:"utilization"`       // 使用率 %
	GasTargetChange float64 `json:"gas_target_change"` // 目标变动 %
	BaseFee         string  `json:"base_fee"`          // Base Fee (ETH)
	BaseFeeGwei     string  `json:"base_fee_gwei"`     // Base Fee (Gwei)

	Difficulty string `json:"difficulty"` // 难度 (PoS下为0)
}

type BlockInternalTxResponse struct {
	ParentHash string                `json:"parent_hash"` // 对应 Blockscout 的 Parent txn hash
	Type       string                `json:"type"`        // Call, Create, Reward, Suicide 等
	Block      uint64                `json:"block"`
	Time       int64                 `json:"time"` // Unix 时间戳
	From       model.AddressIdentity `json:"from"`
	To         model.AddressIdentity `json:"to"`
	Value      string                `json:"value"` // 格式化后的 ETH/pETH 金额
	Status     int                   `json:"status"`
}

type BlockWithdrawalResponse struct {
	Index          uint64                `json:"index"`           // 提款全局索引
	ValidatorIndex uint64                `json:"validator_index"` // 验证者索引
	To             model.AddressIdentity `json:"to"`              // 接收地址
	Value          string                `json:"value"`           // 格式化后的 ETH 金额
}

type ContractOverviewResponse struct {
	Address      string                `json:"address"`
	TokenName    string                `json:"token_name"`
	TokenSymbol  string                `json:"token_symbol"`
	Creator      model.AddressIdentity `json:"creator"`
	DeployTxHash string                `json:"deploy_tx_hash"`
	Timestamp    int64                 `json:"timestamp"` // 部署时间戳

	// 统计信息
	Balance          string `json:"balance"`
	BalanceUSD       string `json:"balance_usd"`
	TokenCount       int64  `json:"token_count"`        // 该地址持有的代币种类数
	TxCount          uint64 `json:"tx_count"`           // 交易笔数
	TransferCount    uint64 `json:"transfer_count"`     // 转账笔数
	GasConsumed      uint64 `json:"gas_consumed"`       // 已消耗 Gas
	LastUpdatedBlock uint64 `json:"last_updated_block"` // 最新余额更新高度
}

type ContractTxResponse struct {
	Hash   string                `json:"hash"`
	Block  uint64                `json:"block"`
	Time   int64                 `json:"time"`   // Unix 时间戳
	Type   string                `json:"type"`   // 交易类型 (Coin Transfer / Contract Call)
	Method string                `json:"method"` // 函数方法名 (如 mint, transfer)
	From   model.AddressIdentity `json:"from"`
	To     model.AddressIdentity `json:"to"`
	Value  string                `json:"value"`  // 格式化后的 ETH 金额
	Fee    string                `json:"fee"`    // 格式化后的手续费 (GasUsed * GasPrice)
	Status int                   `json:"status"` // 1: 成功, 0: 失败
}

type ContractTokenTransferResponse struct {
	Token     string                `json:"token"`      // 代币名称
	Symbol    string                `json:"symbol"`     // 代币符号
	TokenType string                `json:"token_type"` // ERC-20 / ERC-721
	TokenID   string                `json:"token_id"`   // NFT 专用，ERC-20 为空
	Hash      string                `json:"hash"`
	Time      int64                 `json:"time"` // Unix 时间戳
	From      model.AddressIdentity `json:"from"`
	To        model.AddressIdentity `json:"to"`
	Value     string                `json:"value"` // 格式化后的金额
}

type ContractTokenPortfolioResponse struct {
	// 顶部概览
	NetWorth      string `json:"net_worth"`      // 净资产 USD
	NativeBalance string `json:"native_balance"` // 原生币余额 (OBC/pETH)
	NativeValue   string `json:"native_value"`   // 原生币价值 USD
	TokenCount    int64  `json:"token_count"`    // 持有代币种类数
	TokenVlue     string `json:"token_value"`
	// 分页列表在 SuccessPage 包装返回，这里定义行结构
}

type ContractTokenItem struct {
	Asset           string                `json:"asset"` // 名称 (符号)
	Symbol          string                `json:"symbol"`
	Name            string                `json:"name"`
	TokenType       string                `json:"token_type"`       // ERC-20 / ERC-721
	ContractAddress model.AddressIdentity `json:"contract_address"` // 代币的合同地址
	Price           string                `json:"price"`            // 价格 (目前传空)
	Quantity        string                `json:"quantity"`         // 持有数量
	Value           string                `json:"value"`            // 价值 (目前传空)
}
type UnifiedActivityResponse struct {
	Hash      string `json:"hash"`
	Block     uint64 `json:"block"`
	Time      int64  `json:"time"`
	From      string `json:"from"`
	To        string `json:"to"`
	Value     string `json:"value"`     // 格式化后的金额
	Symbol    string `json:"symbol"`    // 币种符号 (ETH, USDT...)
	Type      string `json:"type"`      // "native" (普通), "internal" (内部), "token" (代币)
	Action    string `json:"action"`    // 动作: "Transfer", "Call", "Mint" 等
	Direction string `json:"direction"` // 方向: "IN" / "OUT" / "SELF"
	TokenID   string `json:"token_id"`  // 仅针对 NFT
	Status    int    `json:"status"`    // 状态: 1成功, 0失败
	Contract  string `json:"contract"`  // 如果是代币，记录合约地址
}

type AddressInternalTxResponse struct {
	ParentHash string                `json:"parent_hash"` // 对应 Blockscout 的 Parent txn hash
	Type       string                `json:"type"`        // Call, Create, Reward, Suicide 等
	Block      uint64                `json:"block"`
	Time       int64                 `json:"time"` // 时间戳
	From       model.AddressIdentity `json:"from"`
	To         model.AddressIdentity `json:"to"`
	Value      string                `json:"value"`
	Direction  string                `json:"direction"` // IN / OUT / SELF
}

// ContractInternalTxResponse 返回给前端的 UI 结构
type ContractInternalTxResponse struct {
	ParentHash string `json:"parent_hash"`
	Type       string `json:"type"`
	Block      uint64 `json:"block"`
	Time       int64  `json:"time"`
	From       model.AddressIdentity `json:"from"`
	To         model.AddressIdentity `json:"to"`
	Value      string `json:"value"`
	Status     int    `json:"status"`
}

// ContractBalanceHistoryResponse 返回给前端的 UI 结构
type ContractBalanceHistoryResponse struct {
	Block   uint64 `json:"block"`
	Hash    string `json:"hash"`
	Time    int64  `json:"time"`    // Unix 时间戳
	Balance string `json:"balance"` // 格式化后的余额
	Delta   string `json:"delta"`   // 格式化后的变动值 (带 +/- 符号)
}

type ContractLogResponse struct {
	TxHash   string   `json:"tx_hash"`
	Block    uint64   `json:"block"`
	Time     int64    `json:"time"`
	LogIndex uint     `json:"log_index"`
	Topics   []string `json:"topics"`
	Data     string   `json:"data"`
	// 核心：解码后的对象
	DecodeInputData interface{} `json:"decode_input_data"`
}

type LogEventParam struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Indexed bool   `json:"indexed"`
	Value   string `json:"value"`
}

// TokenOverviewResponse 顶部卡片数据
type TokenOverviewResponse struct {
	Name           string `json:"name"`
	Symbol         string `json:"symbol"`
	TokenType      string `json:"token_type"`
	MaxTotalSupply string `json:"max_total_supply"` // 格式化后的总供应量
	TransfersCount int64  `json:"transfers_count"`  // 累计转移笔数
	HoldersCount   int64  `json:"holders_count"`    // 持有人数
	Decimals       int    `json:"decimals"`         // 精度
}

// TokenTransferItem 列表行数据
type TokenTransferItem struct {
	Hash    string `json:"hash"`
	Time    int64  `json:"time"`   // Unix 时间戳
	Method  string `json:"method"` // 解析后的方法名 (如 transfer)
	From    model.AddressIdentity `json:"from"`
	To      model.AddressIdentity `json:"to"`
	Value   string `json:"value"`    // 格式化后的金额
	TokenID string `json:"token_id"` // NFT 使用
}

type TokenFullDetailsResponse struct {
	Overview  *TokenOverviewResponse `json:"overview"` // 顶部卡片数据
	Transfers struct {
		Items     []TokenTransferItem `json:"items"`
		Total     int64               `json:"total"`
		Page      int                 `json:"page"`
		PageSize  int                 `json:"page_size"`
		TotalPage int64               `json:"total_page"`
	} `json:"transfers"` // 分页列表数据
}

type TokenHolderResponse struct {
	Rank       int    `json:"rank"`       // 排名
	Address    model.AddressIdentity `json:"address"`    // 持有者地址
	Quantity   string `json:"quantity"`   // 持有数量 (格式化后)
	Percentage string `json:"percentage"` // 持仓百分比 (如 19.1%)
}

type ContractCodeResponse struct {
	IsVerified      bool   `json:"is_verified"`
	ContractName    string `json:"contract_name"`
	CompilerVersion string `json:"compiler_version"`
	Optimization    bool   `json:"optimization"`

	// 核心字段
	CreationCode     string `json:"creation_code"`     // Contract creation code
	DeployedBytecode string `json:"deployed_bytecode"` // Deployed bytecode (Runtime)

	SourceCode      string `json:"source_code"`
	ABI             string `json:"abi"`
	ConstructorArgs string `json:"constructor_args"`
	EVMVersion      string `json:"evm_version"`
}
type SearchResponse struct {
	Type    string `json:"type"`   // block, transaction, address, token
	Target  string `json:"target"` // 格式化后的标识符 (Hash/Address/Height)
	ChainID int    `json:"chain_id"`
}

type SearchSuggestionItem struct {
	Type     string `json:"type"`      // block, tx, address, token, contract
	Label    string `json:"label"`     // 主标题（如：USDT）
	SubLabel string `json:"sub_label"` // 副标题（如：Tether USD 或 0x123...）
	Target   string `json:"target"`    // 跳转目标 (Hash/Address/Height)
}

type GlobalChainStats struct {
	TotalBlocks    int64 `json:"total_blocks"`
	TotalTxns      int64 `json:"total_txns"`
	TotalAddresses int64 `json:"total_addresses"`
}

func (s *Service) GetTransactionDetail(chainID int, hash string) (*TxDetailResponse, error) {
	// 1. 获取数据库连接和链配置
	db, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	repo := blockchain.NewRepository(db)

	// 2. 获取交易原始记录
	tx, err := repo.GetTransactionByHash(chainID, hash)
	if err != nil {
		return nil, err
	}

	// 3. 获取该交易所在区块的信息 (关键：为了拿到该块的 BaseFee)
	block, err := repo.GetBlockByHeight(chainID, tx.BlockHeight)
	if err != nil {
		return nil, err
	}

	// 4. 计算费用逻辑
	// 实际手续费 = GasUsed * GasPrice
	gasPriceBI, _ := new(big.Int).SetString(tx.GasPrice, 10)
	gasUsedBI := big.NewInt(int64(tx.GasUsed))
	feeWei := new(big.Int).Mul(gasUsedBI, gasPriceBI)

	// 已销毁费用 = GasUsed * BlockBaseFee
	baseFeeBI, _ := new(big.Int).SetString(block.BaseFee, 10)
	burntWei := new(big.Int).Mul(gasUsedBI, baseFeeBI)

	// 计算 Gas 利用率百分比
	utilization := 0.0
	if tx.GasLimit > 0 {
		utilization = (float64(tx.GasUsed) / float64(tx.GasLimit)) * 100
	}

	// 5. 格式化返回
	statusText := "Success"
	if tx.Status == 0 {
		statusText = "Fail"
	}
	var allAddrs []string
	allAddrs = append(allAddrs, tx.FromAddress)
	allAddrs = append(allAddrs, tx.ToAddress)
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	fromAddrsID := identities[strings.ToLower(tx.FromAddress)]
	toAddrsID := identities[strings.ToLower(tx.ToAddress)]

	return &TxDetailResponse{
		Hash:           tx.Hash,
		Status:         statusText,
		RevertReason:   tx.RevertReason,
		BlockHeight:    tx.BlockHeight,
		Timestamp:      tx.Timestamp.Format("2006-01-02 15:04:05"),
		From:           fromAddrsID,
		To:             toAddrsID,
		Value:          s.formatWei(tx.Value, cfg.Decimals) + " " + cfg.Symbol,
		TxnFee:         s.formatWei(feeWei.String(), cfg.Decimals) + " " + cfg.Symbol,
		GasPrice:       s.formatGWei(tx.GasPrice),
		GasLimit:       tx.GasLimit,
		GasUsed:        tx.GasUsed,
		GasUtilization: fmt.Sprintf("%.2f%%", utilization),
		BaseFee:        s.formatGWei(block.BaseFee),
		MaxFee:         s.formatGWei(tx.MaxFee),
		MaxPriorityFee: s.formatGWei(tx.MaxPriorityFee),
		BurntFees:      s.formatWei(burntWei.String(), cfg.Decimals) + " " + cfg.Symbol,
		TxType:         tx.TxType,
	}, nil
}

func (s *Service) GetTxTokenTransfers(chainID int, hash string, tokenType string) ([]TxTokenTransferResponse, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取强类型数据
	rawList, err := repo.GetTokenTransfersByHash(chainID, hash, tokenType)
	if err != nil {
		return nil, err
	}

	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []TxTokenTransferResponse
	for _, item := range rawList {
		// --- A. 处理类型显示 ---
		tType := strings.ToUpper(item.TokenType)
		if tType == "" || tType == "<NIL>" {
			tType = "ERC-20"
		}

		// --- B. 格式化金额 (Value) ---
		formattedValue := ""
		// 遵循之前的逻辑：NFT 传空，ERC20 换算精度
		if strings.Contains(tType, "721") || strings.Contains(tType, "1155") {
			formattedValue = ""
		} else {
			// item.Amount 已经是干净的字符串，如 "1000000000000000000"
			// item.Decimals 默认如果是 0，需要给个保底值 18
			dec := item.Decimals
			if dec == 0 && tType == "ERC-20" {
				dec = 18
			}
			formattedValue = s.formatWei(item.Amount, dec)
		}

		// --- C. 组装 Token 显示名称 ---
		tokenDisplay := ""
		if item.TokenName != "" {
			tokenDisplay = fmt.Sprintf("%s (%s)", item.TokenName, item.Symbol)
		} else {
			tokenDisplay = item.ContractAddress // 没元数据时显示合约地址
		}

		fromAddrsID := identities[strings.ToLower(item.FromAddress)]
		toAddrsID := identities[strings.ToLower(item.ToAddress)]

		// --- D. 组装数据 ---
		resp = append(resp, TxTokenTransferResponse{
			Token:     tokenDisplay,
			TokenID:   item.TokenID,
			From:      fromAddrsID,
			To:        toAddrsID,
			Value:     formattedValue,
			TokenType: tType,
			Method:    "Transfer",
		})
	}
	return resp, nil
}
func (s *Service) GetTxInternalTxs(chainID int, hash string) ([]TxInternalTxResponse, error) {
	db, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取原始数据
	dbList, err := repo.GetInternalTxsByHash(chainID, hash)
	if err != nil {
		return nil, err
	}
	var allAddrs []string
	for _, t := range dbList {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)
	var resp []TxInternalTxResponse
	for _, itx := range dbList {
		// 2. 状态逻辑：
		// 在 EVM 中，如果主交易成功，内部交易通常也是成功的
		// 如果主交易失败，内部交易会被回滚
		// 这里暂定为 Success，如果你的 Scanner 记录了 sub-call 失败，则动态判断
		statusText := "Success"

		fromAddrsID := identities[strings.ToLower(itx.FromAddress)]
		toAddrsID := identities[strings.ToLower(itx.ToAddress)]

		resp = append(resp, TxInternalTxResponse{
			Type:   itx.Type,
			Status: statusText,
			From:   fromAddrsID,
			To:     toAddrsID,
			// 转换金额
			Value:    s.formatWei(itx.Value, cfg.Decimals) + " " + cfg.Symbol,
			GasLimit: itx.GasLimit,
		})
	}
	return resp, nil
}

func (s *Service) GetTxLogs(chainID int, hash string) ([]TxLogResponse, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil { return nil, err }
	repo := blockchain.NewRepository(db)

	rawLogs, _ := repo.GetLogsByTxHash(chainID, hash)

	// --- 第一步：初步解码并收集所有可能出现的地址 ---
	var allAddrStrings []string
	type tempLogResult struct {
		raw     model.Log
		decoded *DecodedLogData
	}
	var tempResults []tempLogResult

	for _, l := range rawLogs {
		// 收集日志抛出者地址
		allAddrStrings = append(allAddrStrings, l.Address)

		// 尝试解码
		abiStr := s.getABIWithCache(context.Background(), chainID, l.Address)
		topics := l.GetTopics()
		
		var decoded *DecodedLogData
		if abiStr != "" && len(topics) > 0 {
			// 注意：这里需要确保 s.decodeSingleLog 返回的是 *DecodedLogData 指针
			res, _ := s.decodeSingleLog(abiStr, topics, l.Data)
			if d, ok := res.(*DecodedLogData); ok {
				decoded = d
				// 收集解码出来的参数里的地址
				for _, p := range d.Params {
					if p.Type == "address" {
						if addrStr, ok := p.Value.(string); ok {
							allAddrStrings = append(allAddrStrings, addrStr)
						}
					}
				}
			}
		}
		tempResults = append(tempResults, tempLogResult{l, decoded})
	}

	// --- 第二步：批量识别所有收集到的地址 ( emitter + params ) ---
	// 这一次调用会查 Redis/DB 识别所有地址的身份
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrStrings)

	// --- 第三步：最终组装并替换 ---
	var resp []TxLogResponse
	for _, tr := range tempResults {
		// 1. 处理解码数据里的地址替换
		if tr.decoded != nil {
			for i, p := range tr.decoded.Params {
				if p.Type == "address" {
					if addrStr, ok := p.Value.(string); ok {
						// 将原始 hex 字符串替换为 Identity 对象
						tr.decoded.Params[i].Value = identities[strings.ToLower(addrStr)]
					}
				}
			}
		}

		// 2. 组装响应
		resp = append(resp, TxLogResponse{
			Index:           tr.raw.LogIndex,
			Address:         identities[strings.ToLower(tr.raw.Address)], // 日志抛出者身份
			Topics:          tr.raw.GetTopics(),
			Data:            tr.raw.Data,
			DecodeInputData: tr.decoded,
		})
	}

	return resp, nil
}

// getABIWithCache 获取 ABI，逻辑：Redis -> DB -> Redis
func (s *Service) getABIWithCache(ctx context.Context, chainID int, address string) string {
	addr := strings.ToLower(address)
	// 1. 构造 Redis Key (例如 chainscan:abi:555555555:0xabc...)
	cacheKey := fmt.Sprintf("chainscan:abi:%d:%s", chainID, addr)

	// 2. 尝试从 Redis 读取
	if val, err := redis.RDB.Get(ctx, cacheKey).Result(); err == nil && val != "" {
		return val
	}

	// 3. Redis 没命中，从数据库查
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return ""
	}

	var contract model.Contract
	err = db.Table(fmt.Sprintf("chain_%d.contracts", chainID)).
		Where("address = ? AND verified_at IS NOT NULL", addr).
		Select("abi").First(&contract).Error

	if err != nil || contract.ABI == "" {
		return ""
	}

	// 4. 查到后，存入 Redis，设置过期时间（建议 24 小时，因为 ABI 几乎不变）
	redis.RDB.Set(ctx, cacheKey, contract.ABI, 24*time.Hour)

	return contract.ABI
}

// decodeSingleLog 利用 ABI 解析单条日志
func (s *Service) decodeSingleLog(abiStr string, topics []string, data string) (interface{}, error) {
	if abiStr == "" || len(topics) == 0 {
		return nil, nil
	}

	// 1. 解析 ABI
	contractABI, err := abi.JSON(strings.NewReader(abiStr))
	if err != nil {
		return nil, err
	}

	// 2. 获取 Topic0
	topic0 := common.HexToHash(topics[0])

	// 3. 在 ABI 中匹配事件定义
	event, err := contractABI.EventByID(topic0)
	if err != nil {
		return nil, nil
	} // ABI里没定义这个事件，无法解码

	// --- 【核心新增】：构造完整签名字符串 ---
	var paramsStrings []string
	for _, input := range event.Inputs {
		indexedStr := ""
		if input.Indexed {
			indexedStr = "indexed " // 如果是索引字段，加上这个关键字
		}
		// 拼接格式：类型 + 是否索引 + 名称 (例如: address indexed from)
		paramsStrings = append(paramsStrings, fmt.Sprintf("%s %s%s", input.Type.String(), indexedStr, input.Name))
	}
	// 组合成：EventName(param1, param2, ...)
	fullCallSignature := fmt.Sprintf("%s(%s)", event.Name, strings.Join(paramsStrings, ", "))

	// 4. 解析非索引参数 (Data 部分)
	decodedData := make(map[string]interface{})
	if data != "" && data != "0x" {
		err = event.Inputs.UnpackIntoMap(decodedData, common.FromHex(data))
		if err != nil {
			return nil, err
		}
	}

	// 5. 组装参数列表 (对标 Blockscout 的格式)

	var params []LogParam
	indexedCount := 1 // Topic0 占了第一个位置，所以从 1 开始

	for _, input := range event.Inputs {
		p := LogParam{
			Name:    input.Name,
			Type:    input.Type.String(),
			Indexed: input.Indexed,
		}

		if input.Indexed {
			if indexedCount < len(topics) {
				t := topics[indexedCount]
				if input.Type.String() == "address" {
					p.Value = common.HexToAddress(t).Hex()
				} else if strings.Contains(input.Type.String(), "uint") {
					// --- 修复：将 uint256 的 Topic 转为 10 进制 ---
					valBI := common.HexToHash(t).Big()
					p.Value = valBI.String() // 这样就会变成 "4"
				} else {
					p.Value = t
				}
				indexedCount++
			}
		} else {
			// 从解析后的 Data 中提取
			p.Value = decodedData[input.Name]
			// 如果是地址，转为 Checksum 格式
			if input.Type.String() == "address" {
				if addr, ok := p.Value.(common.Address); ok {
					p.Value = addr.Hex()
				}
			}
		}
		params = append(params, p)
	}

	// 返回结构化数据
 return &DecodedLogData{
        EventName: event.Name,
        MethodID:  topics[0][2:10],
        Call:      fullCallSignature,
        Params:    params,
    }, nil
}

func (s *Service) GetTransactionState(chainID int, hash string) ([]TxStateResponse, error) {
	var finalResp []TxStateResponse
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	repo := blockchain.NewRepository(db)

	// --- 1. 获取 Native 余额变动 (精准 Before/After) ---
	nativeChanges, _ := repo.GetBalanceChangesByHash(chainID, hash)
	tokenTransfers, err := repo.GetTokenTransfersByHash(chainID, hash, "")
	if err != nil {
		return finalResp, nil
	}

	var allAddrs []string
	for _, t := range nativeChanges {
		allAddrs = append(allAddrs, t.Address)
	}
	for _, tx := range tokenTransfers {
		allAddrs = append(allAddrs, tx.FromAddress)
		allAddrs = append(allAddrs, tx.ToAddress)
	}

	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	for _, nc := range nativeChanges {
		AddrsID := identities[strings.ToLower(nc.Address)]

		finalResp = append(finalResp, TxStateResponse{
			Type:    "Native",
			Address: AddrsID,
			Before:  s.formatWei(nc.BeforeValue, 18),
			After:   s.formatWei(nc.AfterValue, 18),
			Change:  s.formatWei(nc.ChangeValue, 18),
			Symbol:  nc.AssetSymbol,
			TokenID: "", // Native 不显示 Token ID
		})
	}

	// --- 2. 获取 Token/NFT 转账记录 ---
	// 注意：这里的 tokenTransfers 现在是 []TxTokenTransferScanResult 类型

	for _, tt := range tokenTransfers {
		// --- 核心修改点：改用点号访问结构体字段 ---
		tType := strings.ToUpper(tt.TokenType)
		if tType == "" {
			tType = "ERC-20"
		}

		symbol := tt.Symbol
		tokenID := tt.TokenID

		// 根据代币类型决定显示的变动数值
		displayAmount := ""
		if strings.Contains(tType, "721") || strings.Contains(tType, "1155") {
			displayAmount = "1" // NFT 变动基础值为 1
		} else {
			// ERC20 使用之前重构过的字符串 Amount 和 Decimals
			displayAmount = s.formatWei(tt.Amount, tt.Decimals)
		}
		fromAddrsID := identities[strings.ToLower(tt.FromAddress)]
		toAddrsID := identities[strings.ToLower(tt.ToAddress)]

		// 支出方记录 (From)
		if tt.FromAddress != "0x0000000000000000000000000000000000000000" {
			finalResp = append(finalResp, TxStateResponse{
				Type:    tType,
				Address: fromAddrsID,
				Before:  "",
				After:   "",
				Change:  "-" + displayAmount,
				Symbol:  symbol,
				TokenID: tokenID,
			})
		}

		// 接收方记录 (To)
		if tt.ToAddress != "0x0000000000000000000000000000000000000000" {
			finalResp = append(finalResp, TxStateResponse{
				Type:    tType,
				Address: toAddrsID,
				Before:  "",
				After:   "",
				Change:  "+" + displayAmount,
				Symbol:  symbol,
				TokenID: tokenID,
			})
		}
	}

	return finalResp, nil
}

func (s *Service) GetAddressOverview(chainID int, address string) (*AddressOverviewResponse, error) {
	// 1. 获取对应链的数据库连接
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}

	addrLower := strings.ToLower(address)

	// 2. 从已有的 addresses 表中直接查询统计数据
	// 这一步非常快，因为 BalanceWorker 已经把复杂的计算预处理好了
	var addrInfo model.Address
	err = db.Table(fmt.Sprintf("chain_%d.addresses", chainID)).
		Where("address = ?", addrLower).
		First(&addrInfo).Error

	if err != nil {
		// 如果数据库里完全查不到（新地址，尚未触发 BalanceWorker），返回基础的空状态
		return &AddressOverviewResponse{
			Address:          common.HexToAddress(address).Hex(),
			Balance:          "0",
			BalanceUSD:       "0.00",
			NetWorth:         "0.00",
			LastUpdatedBlock: 0,
		}, nil
	}

	// 3. 统计该地址持有的代币种类数量 (查询 token_balances 表)
	var tokenCount int64
	db.Table(fmt.Sprintf("chain_%d.token_balances", chainID)).
		Where("owner_address = ? AND balance > 0", addrLower).
		Count(&tokenCount)

	// 4. 金额格式化与简单的法币换算
	ethBalance := s.formatWei(addrInfo.Balance, 18)

	// 这里可以接入后续的价格服务，暂时根据 ChainConfig 或写死一个模拟价格
	// 比如：假设 pETH 价格为 3000
	// mockPrice := 3000.0
	// fBal, _ := strconv.ParseFloat(ethBalance, 64)
	// usdValue := fBal * mockPrice

	// 5. 组装返回结果
	return &AddressOverviewResponse{
		Address:          common.HexToAddress(addrInfo.Address).Hex(),
		Balance:          ethBalance,
		BalanceUSD:       "",
		TokenCount:       tokenCount,
		NetWorth:         "", // 暂时只算原生币，后续可累加所有 Token 价值
		TxCount:          addrInfo.TxCount,
		TransferCount:    addrInfo.TransferCount,
		GasConsumed:      addrInfo.GasConsumed,
		LastUpdatedBlock: addrInfo.LastUpdatedBlock, // 返回最后更新的那个区块高度
	}, nil
}

func (s *Service) GetAddressTransactions(chainID int, address string, direction string, page, pageSize int) ([]AddressTxResponse, int64, error) {
	// 获取该链对应的库
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 调用仓库获取原始数据
	rawTxs, total, err := repo.GetAddressTransactions(chainID, address, direction, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	var allAddrs []string
	for _, t := range rawTxs {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)
	var resp []AddressTxResponse
	addrLower := strings.ToLower(address)

	for _, tx := range rawTxs {
		// --- A. 计算手续费 (Fee = GasUsed * GasPrice) ---
		gasUsed := new(big.Int).SetUint64(tx.GasUsed)
		gasPrice, _ := new(big.Int).SetString(tx.GasPrice, 10)
		feeWei := new(big.Int).Mul(gasUsed, gasPrice)

		fromID := identities[strings.ToLower(tx.FromAddress)]
		toID := identities[strings.ToLower(tx.ToAddress)]

		// --- B. 判断资金流向 (Direction) ---
		dir := "IN"
		if strings.ToLower(tx.FromAddress) == addrLower {
			dir = "OUT"
			if strings.ToLower(tx.ToAddress) == addrLower {
				dir = "SELF" // 自己转给自己
			}
		}

		// --- C. 识别交易类型 ---
		txType := "Contract Call"
		// 逻辑：如果有 Value 且 InputData 为空，通常是普通转账
		if tx.Value != "0" && (tx.InputData == "0x" || tx.InputData == "") {
			txType = "Coin Transfer"
		}

		// --- D. 组装数据并转换精度 ---
		resp = append(resp, AddressTxResponse{
			Hash:      tx.Hash,
			Time:      tx.Timestamp.Unix(),
			Type:      txType,
			Method:    tx.Method,
			Block:     tx.BlockHeight,
			From:      fromID,
			To:        toID,
			Value:     s.formatWei(tx.Value, 18),
			Fee:       s.formatWei(feeWei.String(), 18),
			Direction: dir,
			Status:    tx.Status,
		})
	}

	return resp, total, nil
}

func (s *Service) GetAddressTokenTransfers(chainID int, address string, tokenType string, page, pageSize int) ([]AddressTokenTransferResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取强类型原始数据
	rawList, total, err := repo.GetAddressTokenTransfers(chainID, address, tokenType, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []AddressTokenTransferResponse
	addrLower := strings.ToLower(address)

	for _, item := range rawList {
		// --- 1. 格式化代币类型 ---
		tType := strings.ToUpper(item.TType)
		if tType == "" {
			tType = "ERC20"
		}

		// --- 2. 处理金额显示逻辑 ---
		formattedVal := ""
		// 统一处理 NFT 逻辑：只要是 NFT，Value 传空
		if strings.Contains(tType, "721") || strings.Contains(tType, "1155") {
			formattedVal = ""
		} else {
			// ERC20: 使用 item.Amount (此时已经是安全的字符串) 调用 formatWei
			formattedVal = s.formatWei(item.Amount, item.Decimals)
		}

		// --- 3. 判断流向 (保持不变) ---
		direction := "IN"
		if strings.ToLower(item.FromAddress) == addrLower {
			direction = "OUT"
			if strings.ToLower(item.ToAddress) == addrLower {
				direction = "SELF"
			}
		}

		fromID := identities[strings.ToLower(item.FromAddress)]
		toID := identities[strings.ToLower(item.ToAddress)]

		// --- 4. 组装响应 ---
		resp = append(resp, AddressTokenTransferResponse{
			Token:        fmt.Sprintf("%s (%s)", item.TokenName, item.Symbol),
			TokenAddress: common.HexToAddress(item.ContractAddress).Hex(),
			TokenID:      item.TokenID,
			Hash:         item.Hash,
			Time:         item.Timestamp.Unix(),
			From:         fromID,
			To:           toID,
			Value:        formattedVal,
			TokenType:    tType,
			Direction:    direction,
		})
	}

	return resp, total, nil
}

func (s *Service) GetAddressTokenPortfolio(chainID int, address string, tokenType string, page, pageSize int) (*TokenPortfolioResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)
	addrLower := strings.ToLower(address)

	// --- 1. 获取 Header 信息 (Header 通常显示全量汇总，不受列表筛选影响) ---
	var addrInfo model.Address
	db.Table(fmt.Sprintf("chain_%d.addresses", chainID)).Where("address = ?", addrLower).First(&addrInfo)

	var totalTokenCount int64
	db.Table(fmt.Sprintf("chain_%d.token_balances", chainID)).
		Where("owner_address = ? AND balance > '0'", addrLower).Count(&totalTokenCount)

	header := TokenPortfolioHeader{
		NetWorth:      "0.00",
		EthBalance:    s.formatWei(addrInfo.Balance, 18),
		EthValueUSD:   "0.00",
		TokenCount:    totalTokenCount, // 这里显示该地址拥有的所有代币种类总数
		TokenValueUSD: "0.00",
	}

	// --- 2. 获取经过筛选的 List 列表 ---
	// 传入 tokenType
	rawList, total, err := repo.GetAddressTokenBalances(chainID, address, tokenType, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.TokenAddress)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)
	var list []TokenBalanceItem
	for _, item := range rawList {
		tType := strings.ToUpper(item.TType)
		if tType == "" {
			tType = "ERC-20"
		}
		contractAddrsID := identities[strings.ToLower(item.TokenAddress)]

		qty := ""
		// 识别 NFT 逻辑
		if strings.Contains(tType, "721") || strings.Contains(tType, "1155") {
			qty = ""
		} else {
			qty = s.formatWei(item.RawBalance, item.Decimals)
		}

		list = append(list, TokenBalanceItem{
			Asset:           fmt.Sprintf("%s (%s)", item.Name, item.Symbol),
			Symbol:          item.Symbol,
			Name:            item.Name,
			TokenType:       tType,
			ContractAddress: contractAddrsID,
			Price:           "",
			Quantity:        qty,
			Value:           "",
		})
	}

	return &TokenPortfolioResponse{
		Header: []TokenPortfolioHeader{header},
		List:   list,
	}, total, nil
}

func (s *Service) GetAddressInternalTransactions(chainID int, address string, direction string, page, pageSize int) ([]AddressInternalTxResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	rawItxs, total, err := repo.GetAddressInternalTransactions(chainID, address, direction, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var resp []AddressInternalTxResponse
	addrLower := strings.ToLower(address)

	var allAddrs []string
	for _, t := range rawItxs {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	for _, itx := range rawItxs {
		// --- A. 判断方向 ---
		dir := "IN"
		if strings.ToLower(itx.FromAddress) == addrLower {
			dir = "OUT"
			if strings.ToLower(itx.ToAddress) == addrLower {
				dir = "SELF"
			}
		}
		fromID := identities[strings.ToLower(itx.FromAddress)]
		toID := identities[strings.ToLower(itx.ToAddress)]

		// --- B. 组装数据 ---
		resp = append(resp, AddressInternalTxResponse{
			ParentHash: itx.ParentHash,          // 这里存储的是触发该内部交易的主交易 Hash
			Type:       strings.Title(itx.Type), // 例如 call -> Call
			Block:      itx.BlockHeight,
			Time:       itx.Timestamp.Unix(),
			From:       fromID,
			To:         toID,
			Value:      s.formatWei(itx.Value, 18),
			Direction:  dir,
		})
	}

	return resp, total, nil
}

func (s *Service) GetAddressBalanceHistory(chainID int, address string, page, pageSize int) ([]AddressBalanceHistoryResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	rawList, total, err := repo.GetAddressBalanceHistory(chainID, address, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var resp []AddressBalanceHistoryResponse
	for _, item := range rawList {
		// 格式化 Balance (交易后的余额)
		afterVal := fmt.Sprint(item["after_value"])
		balanceEth := s.formatWei(afterVal, 18)

		// 格式化 Delta (变动值)
		changeVal := fmt.Sprint(item["change_value"])
		deltaEth := s.formatWei(changeVal, 18)
		// 加上正号
		if !strings.HasPrefix(deltaEth, "-") && deltaEth != "0" {
			deltaEth = "+" + deltaEth
		}

		resp = append(resp, AddressBalanceHistoryResponse{
			Block:   uint64(item["block_height"].(int64)),
			Hash:    fmt.Sprint(item["tx_hash"]),
			Time:    item["timestamp"].(time.Time).Unix(),
			Balance: balanceEth,
			Delta:   deltaEth,
		})
	}

	return resp, total, nil
}
func (s *Service) GetBlockDetail(chainID int, heightOrHash string) (*BlockDetailResponse, error) {
	// 1. 获取主库配置 (读取静态奖励设置)
	var cfg model.ChainConfig
	if err := database.Mgr.MainDB.Where("id = ?", chainID).First(&cfg).Error; err != nil {
		return nil, fmt.Errorf("无法从主库获取链配置: %v", err)
	}

	staticRewardStr := cfg.StaticBlockReward
	if staticRewardStr == "" {
		staticRewardStr = "0"
	}

	// 2. 获取业务库数据
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	repo := blockchain.NewRepository(db)

	block, wdCount, err := repo.GetBlockDetail(chainID, heightOrHash)
	if err != nil {
		return nil, err
	}

	// 3. 核心逻辑计算
	// biReward: 数据库存的是 Static + Tips (验证者实得)
	biReward, _ := new(big.Int).SetString(block.BlockReward, 10)

	biActualBurnt, _ := new(big.Int).SetString(block.BurntFees, 10)

	biStatic, _ := new(big.Int).SetString(staticRewardStr, 10)

	// 计算 Total Fees (总手续费 = Tips + Burnt)
	// Tips = biReward - biStatic
	biTips := new(big.Int).Sub(biReward, biStatic)
	biTotalFees := new(big.Int).Add(biTips, biActualBurnt)

	// 4. 计算 Gas 利用率
	used, _ := strconv.ParseFloat(block.GasUsed, 64)
	limit, _ := strconv.ParseFloat(block.GasLimit, 64)
	utilization := 0.0
	if limit > 0 {
		utilization = (used / limit) * 100
	}

	var allAddrs []string
	allAddrs = append(allAddrs, block.Miner)
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)
	vilidatorAddrsID := identities[strings.ToLower(block.Miner)]

	return &BlockDetailResponse{
		Height:          block.Height,
		Hash:            block.Hash,
		ParentHash:      block.ParentHash,
		Nonce:           block.Nonce,
		Status:          "Confirmed",
		Timestamp:       block.Timestamp.Unix(),
		Size:            block.Size,
		TxCount:         block.TxCount,
		WithdrawalCount: wdCount,
		Validator:       vilidatorAddrsID,

		// 公式零件
		StaticReward: s.formatWei(biStatic.String(), 18),
		TotalFees:    s.formatWei(biTotalFees.String(), 18),
		BurntFees:    s.formatWei(biActualBurnt.String(), 18),

		// 基础显示
		BlockReward:     s.formatWei(biReward.String(), 18),
		TotalTips:       s.formatWei(biTips.String(), 18), // 也就是 Priority Fee
		GasUsed:         block.GasUsed,
		GasLimit:        block.GasLimit,
		Utilization:     fmt.Sprintf("%.2f%%", utilization),
		GasTargetChange: block.GasTargetChange,
		BaseFee:         s.formatWei(block.BaseFee, 18),
		BaseFeeGwei:     s.formatWei(block.BaseFee, 9),
		Difficulty:      "0",
	}, nil
}

func (s *Service) GetBlockTransactions(chainID int, height uint64, page, pageSize int) ([]BlockTxResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 调用仓库获取原始数据
	rawTxs, total, err := repo.GetBlockTransactions(chainID, height, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawTxs {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []BlockTxResponse
	for _, tx := range rawTxs {
		// --- A. 计算手续费 (Fee = GasUsed * GasPrice) ---
		gasUsed := new(big.Int).SetUint64(tx.GasUsed)
		gasPrice, _ := new(big.Int).SetString(tx.GasPrice, 10)
		feeWei := new(big.Int).Mul(gasUsed, gasPrice)
		fromID := identities[strings.ToLower(tx.FromAddress)]
		toID := identities[strings.ToLower(tx.ToAddress)]

		// --- B. 识别交易类型 ---
		txType := "Contract Call"
		if tx.Value != "0" && (tx.InputData == "0x" || tx.InputData == "") {
			txType = "Coin Transfer"
		}

		// --- C. 组装数据 ---
		resp = append(resp, BlockTxResponse{
			Hash:   tx.Hash,
			Time:   tx.Timestamp.Unix(),
			Type:   txType,
			Block:  tx.BlockHeight,
			Method: tx.Method,
			From:   fromID,
			To:     toID,
			Value:  s.formatWei(tx.Value, 18),
			Fee:    s.formatWei(feeWei.String(), 18),
			Status: tx.Status,
		})
	}

	return resp, total, nil
}

func (s *Service) GetBlockInternalTransactions(chainID int, height uint64, page, pageSize int) ([]BlockInternalTxResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 调用仓库获取原始数据
	rawItxs, total, err := repo.GetBlockInternalTransactions(chainID, height, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawItxs {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []BlockInternalTxResponse
	for _, itx := range rawItxs {
		fromID := identities[strings.ToLower(itx.FromAddress)]
		toID := identities[strings.ToLower(itx.ToAddress)]

		resp = append(resp, BlockInternalTxResponse{
			ParentHash: itx.ParentHash,
			Type:       strings.Title(itx.Type), // 例如 call -> Call
			Block:      itx.BlockHeight,
			Time:       itx.Timestamp.Unix(),
			From:       fromID,
			To:         toID,
			Value:      s.formatWei(itx.Value, 18),
			Status:     itx.Status,
		})
	}

	return resp, total, nil
}

func (s *Service) GetBlockWithdrawals(chainID int, height uint64, page, pageSize int) ([]BlockWithdrawalResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取原始数据
	rawList, total, err := repo.GetBlockWithdrawals(chainID, height, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawList {
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []BlockWithdrawalResponse
	for _, w := range rawList {
		// --- 核心转换逻辑 ---
		// 协议规定提款单位是 Gwei。使用 formatWei(val, 9) 即可转为 ETH
		// 例如：1550156 Gwei -> 0.01550156 ETH
		ethValue := s.formatWei(w.Value, 9)
		toID := identities[strings.ToLower(w.ToAddress)]
		resp = append(resp, BlockWithdrawalResponse{
			Index:          w.Index,
			ValidatorIndex: w.ValidatorIndex,
			To:             toID,
			Value:          ethValue,
		})
	}

	return resp, total, nil
}

func (s *Service) GetContractOverview(chainID int, address string) (*ContractOverviewResponse, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}

	addrLower := strings.ToLower(address)

	// 1. 获取地址基础统计 (余额、交易数、Gas、最新高度)
	// 对应数据库表：chain_xxx.addresses
	var addrInfo model.Address
	db.Table(fmt.Sprintf("chain_%d.addresses", chainID)).Where("address = ?", addrLower).First(&addrInfo)

	// 2. 修正：获取该合约作为“代币”的总转账笔数
	// 逻辑：统计 token_transfers 表中所有 contract_address 等于当前地址的记录
	var totalTokenTransfers int64
	db.Table(fmt.Sprintf("chain_%d.token_transfers", chainID)).
		Where("contract_address = ?", addrLower).
		Count(&totalTokenTransfers)

	// 3. 获取合约部署信息 (创建者、部署哈希、部署时间)
	var contractInfo model.Contract
	db.Table(fmt.Sprintf("chain_%d.contracts", chainID)).Where("address = ?", addrLower).First(&contractInfo)

	// 4. 获取代币元数据 (名称、符号)
	var tokenInfo model.Token
	db.Table(fmt.Sprintf("chain_%d.tokens", chainID)).Where("address = ?", addrLower).First(&tokenInfo)

	// 5. 统计该地址“持有的”其他代币种类数
	var portfolioCount int64
	db.Table(fmt.Sprintf("chain_%d.token_balances", chainID)).
		Where("owner_address = ? AND balance > '0'", addrLower).
		Count(&portfolioCount)

	// 6. 格式化数据
	ethBalance := s.formatWei(addrInfo.Balance, 18)

	// 确定显示名称
	displayName := tokenInfo.Name
	if displayName == "" {
		displayName = contractInfo.Name
	}
	if displayName == "" {
		displayName = "Unverified Contract"
	}

	var allAddrs []string
	allAddrs = append(allAddrs, contractInfo.Creator)
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)
	vilidatorAddrsID := identities[strings.ToLower(contractInfo.Creator)]

	return &ContractOverviewResponse{
		Address:      common.HexToAddress(address).Hex(),
		TokenName:    displayName,
		TokenSymbol:  tokenInfo.Symbol,
		Creator:      vilidatorAddrsID,
		DeployTxHash: contractInfo.DeployTxHash,
		Timestamp:    contractInfo.Timestamp.Unix(),
		Balance:      ethBalance,
		BalanceUSD:   "0.00", // 占位
		TokenCount:   portfolioCount,
		TxCount:      addrInfo.TxCount,
		// 使用修正后的统计值
		TransferCount: uint64(totalTokenTransfers),
		GasConsumed:   addrInfo.GasConsumed,
		// 确保映射了 addrInfo 里的值
		LastUpdatedBlock: addrInfo.LastUpdatedBlock,
	}, nil
}

func (s *Service) GetContractTransactions(chainID int, address string, page, pageSize int) ([]ContractTxResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取原始交易数据
	rawTxs, total, err := repo.GetContractTransactions(chainID, address, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawTxs {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []ContractTxResponse
	for _, tx := range rawTxs {
		// --- A. 计算手续费 (Fee = GasUsed * GasPrice) ---
		gasUsed := new(big.Int).SetUint64(tx.GasUsed)
		gasPrice, _ := new(big.Int).SetString(tx.GasPrice, 10)
		feeWei := new(big.Int).Mul(gasUsed, gasPrice)

		fromID := identities[strings.ToLower(tx.FromAddress)]
		toID := identities[strings.ToLower(tx.ToAddress)]

		// --- B. 识别交易类型 ---
		txType := "Contract Call"
		if tx.Value != "0" && (tx.InputData == "0x" || tx.InputData == "") {
			txType = "Coin Transfer"
		}

		// --- C. 组装并转换精度 ---
		resp = append(resp, ContractTxResponse{
			Hash:   tx.Hash,
			Block:  tx.BlockHeight,
			Time:   tx.Timestamp.Unix(),
			Type:   txType,
			Method: tx.Method, // 使用扫描器解析出的 Method 字段
			From:   fromID,
			To:     toID,
			Value:  s.formatWei(tx.Value, 18),
			Fee:    s.formatWei(feeWei.String(), 18),
			Status: tx.Status,
		})
	}

	return resp, total, nil
}

func (s *Service) GetContractTokenTransfers(chainID int, address string, tokenType string, page, pageSize int) ([]ContractTokenTransferResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取强类型原始数据 (注意：Repository 此时也必须返回 []TokenTransferScanResult)
	rawList, total, err := repo.GetContractTokenTransfers(chainID, address, tokenType, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []ContractTokenTransferResponse
	for _, item := range rawList {

		fromID := identities[strings.ToLower(item.FromAddress)]
		toID := identities[strings.ToLower(item.ToAddress)]

		// --- A. 格式化代币类型 ---
		tType := strings.ToUpper(item.TType)
		if tType == "" {
			tType = "ERC20"
		}

		// --- B. 格式化金额 (按照要求：NFT 传空) ---
		formattedVal := ""
		if strings.Contains(tType, "721") || strings.Contains(tType, "1155") {
			formattedVal = ""
		} else {
			// ERC20 使用安全的字符串 Amount
			formattedVal = s.formatWei(item.Amount, item.Decimals)
		}

		// --- C. 组装响应 (现在全部用 item.字段名 访问，不再有 map 报错) ---
		resp = append(resp, ContractTokenTransferResponse{
			Token:     fmt.Sprintf("%s (%s)", item.TokenName, item.Symbol),
			Symbol:    item.Symbol,
			TokenType: tType,
			TokenID:   item.TokenID,
			Hash:      item.Hash,
			Time:      item.Timestamp.Unix(),
			From:      fromID,
			To:        toID,
			Value:     formattedVal,
		})
	}

	return resp, total, nil
}

func (s *Service) GetContractTokenPortfolio(chainID int, address string, tokenType string, page, pageSize int) (*ContractTokenPortfolioResponse, []ContractTokenItem, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, nil, 0, err
	}
	repo := blockchain.NewRepository(db)
	addrLower := strings.ToLower(address)

	// --- A. 获取顶部汇总信息 ---
	var addrInfo model.Address
	db.Table(fmt.Sprintf("chain_%d.addresses", chainID)).Where("address = ?", addrLower).First(&addrInfo)

	var tokenCount int64
	db.Table(fmt.Sprintf("chain_%d.token_balances", chainID)).
		Where("owner_address = ? AND balance > '0'", addrLower).Count(&tokenCount)

	header := &ContractTokenPortfolioResponse{
		NetWorth:      "0.00", // 价格功能暂无
		NativeBalance: s.formatWei(addrInfo.Balance, 18),
		NativeValue:   "0.00",
		TokenCount:    tokenCount,
		TokenVlue:     "0.00",
	}

	// 2. 获取列表数据 (现在是强类型的)
	rawList, total, err := repo.GetContractHeldTokens(chainID, address, tokenType, page, pageSize)
	if err != nil {
		return nil, nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.TokenAddress)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var list []ContractTokenItem
	for _, item := range rawList {
		// 1. 统一转换类型标签
		tType := strings.ToUpper(item.TType)
		if tType == "" {
			tType = "ERC-20"
		}

		// 2. 处理数量显示逻辑
		qty := ""
		// 识别所有的 NFT 类型 (ERC721, ERC1155)
		if strings.Contains(tType, "721") || strings.Contains(tType, "1155") {
			// 按照你的要求：如果是 NFT，直接传空字符串
			qty = ""
		} else {
			// 如果是 ERC20，继续使用你之前的 formatWei 逻辑
			qty = s.formatWei(item.RawBalance, item.Decimals)
		}

		contractAddrID := identities[strings.ToLower(item.TokenAddress)]

		// 3. 组装行数据
		list = append(list, ContractTokenItem{
			Asset:           fmt.Sprintf("%s (%s)", item.Name, item.Symbol),
			Symbol:          item.Symbol,
			Name:            item.Name,
			TokenType:       tType,
			ContractAddress: contractAddrID,
			Price:           "",
			Quantity:        qty, // NFT 这里会是 ""
			Value:           "",
		})
	}

	return header, list, total, nil
}

func (s *Service) GetUnifiedActivities(chainID int, address string, page, pageSize int) ([]UnifiedActivityResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取强类型数据
	rawList, total, err := repo.GetAddressAllActivities(chainID, address, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var resp []UnifiedActivityResponse
	addrLower := strings.ToLower(address)

	for _, item := range rawList {
		// --- A. 判定方向 ---
		direction := "IN"
		if strings.ToLower(item.FromAddress) == addrLower {
			direction = "OUT"
			if strings.ToLower(item.ToAddress) == addrLower {
				direction = "SELF"
			}
		}

		// --- B. 处理币种和精度 ---
		symbol := item.Symbol
		if symbol == "NATIVE" {
			symbol = "pETH" // 根据配置获取
		}

		// --- C. 格式化金额 (重点) ---
		// 由于 item.Value 已经是 string，且没有 e+，formatWei 会处理得很完美
		displayValue := ""
		if strings.Contains(strings.ToUpper(item.Action), "NFT") || item.TokenID != "" {
			displayValue = "" // NFT 传空
		} else {
			displayValue = s.formatWei(item.Value, int(item.Decimals))
		}

		resp = append(resp, UnifiedActivityResponse{
			Type:      item.Type,
			Hash:      item.Hash,
			Block:     item.BlockHeight,
			Time:      item.Timestamp.Unix(),
			From:      common.HexToAddress(item.FromAddress).Hex(),
			To:        common.HexToAddress(item.ToAddress).Hex(),
			Value:     displayValue,
			Symbol:    symbol,
			Action:    item.Action,
			Status:    int(item.Status),
			TokenID:   item.TokenID,
			Direction: direction,
			Contract:  item.Contract,
		})
	}
	return resp, total, nil
}

func (s *Service) GetContractInternalTxs(chainID int, address string, page, pageSize int) ([]ContractInternalTxResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取强类型原始数据
	rawList, total, err := repo.GetContractInternalTxs(chainID, address, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)


	var resp []ContractInternalTxResponse
	for _, item := range rawList {
		fromID := identities[strings.ToLower(item.FromAddress)]
		toID := identities[strings.ToLower(item.ToAddress)]

		// 2. 格式化金额 (原生币始终是 18 位)
		// item.Value 已经是 string，绝对没有科学计数法
		formattedValue := s.formatWei(item.Value, 18)

		// 3. 组装响应
		resp = append(resp, ContractInternalTxResponse{
			ParentHash: item.ParentHash,
			Type:       strings.Title(item.Type), // 例如 call -> Call
			Block:      item.BlockHeight,
			Time:       item.Timestamp.Unix(),
			From:       fromID,
			To:         toID,
			Value:      formattedValue,
			Status:     item.Status,
		})
	}

	return resp, total, nil
}

func (s *Service) GetContractBalanceHistory(chainID int, address string, page, pageSize int) ([]ContractBalanceHistoryResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取强类型原始数据
	rawList, total, err := repo.GetContractBalanceHistory(chainID, address, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var resp []ContractBalanceHistoryResponse
	for _, item := range rawList {
		// --- A. 格式化余额 (AfterValue) ---
		balanceEth := s.formatWei(item.AfterValue, 18)

		// --- B. 格式化变动值 (Delta/ChangeValue) ---
		deltaEth := s.formatWei(item.ChangeValue, 18)
		// 加上正负号增强可读性
		if !strings.HasPrefix(deltaEth, "-") && deltaEth != "0" {
			deltaEth = "+" + deltaEth
		}

		resp = append(resp, ContractBalanceHistoryResponse{
			Block:   item.BlockHeight,
			Hash:    item.TxHash,
			Time:    item.Timestamp.Unix(),
			Balance: balanceEth,
			Delta:   deltaEth,
		})
	}

	return resp, total, nil
}

func (s *Service) GetContractLogs(chainID int, address string, page, pageSize int) ([]ContractLogResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取原始日志分页数据
	rawLogs, total, err := repo.GetContractLogs(chainID, address, page, pageSize)
	if err != nil {
		return nil, 0, err
	}



		// --- 第一步：初步解码并收集所有可能出现的地址 ---
	var allAddrStrings []string
	type tempLogResult struct {
		raw     model.Log
		decoded *DecodedLogData
	}
	var tempResults []tempLogResult

	for _, l := range rawLogs {
		// 收集日志抛出者地址
		allAddrStrings = append(allAddrStrings, l.Address)

		// 尝试解码
		abiStr := s.getABIWithCache(context.Background(), chainID, l.Address)
		topics := l.GetTopics()
		
		var decoded *DecodedLogData
		if abiStr != "" && len(topics) > 0 {
			// 注意：这里需要确保 s.decodeSingleLog 返回的是 *DecodedLogData 指针
			res, _ := s.decodeSingleLog(abiStr, topics, l.Data)
			if d, ok := res.(*DecodedLogData); ok {
				decoded = d
				// 收集解码出来的参数里的地址
				for _, p := range d.Params {
					if p.Type == "address" {
						if addrStr, ok := p.Value.(string); ok {
							allAddrStrings = append(allAddrStrings, addrStr)
						}
					}
				}
			}
		}
		tempResults = append(tempResults, tempLogResult{l, decoded})
	}

	// --- 第二步：批量识别所有收集到的地址 ( emitter + params ) ---
	// 这一次调用会查 Redis/DB 识别所有地址的身份
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrStrings)


	var resp []ContractLogResponse
	for _, l := range tempResults {
		// 3. 处理 Topics (去掉空格并转为数组)
		topics := l.raw.GetTopics()

		if l.decoded != nil {
			for i, p := range l.decoded.Params {
				if p.Type == "address" {
					if addrStr, ok := p.Value.(string); ok {
						// 将原始 hex 字符串替换为 Identity 对象
						l.decoded.Params[i].Value = identities[strings.ToLower(addrStr)]
					}
				}
			}
		}

		

		
		resp = append(resp, ContractLogResponse{
			TxHash:          l.raw.TxHash,
			Block:           l.raw.BlockHeight,
			Time:            l.raw.Timestamp.Unix(),
			LogIndex:        l.raw.LogIndex,
			Topics:          topics,
			Data:            l.raw.Data,
			DecodeInputData: l.decoded,
		})
	}

	return resp, total, nil
}

func (s *Service) GetTokenDetailOverview(chainID int, address string) (*TokenOverviewResponse, error) {
	// 1. 获取库连接
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	repo := blockchain.NewRepository(db)

	// 2. 调用 Repo 获取统计
	data, err := repo.GetTokenDetailStats(chainID, address)
	if err != nil {
		return nil, err
	}

	token := data["token"].(model.Token)

	// 3. 格式化总供应量
	// 注意：如果是 NFT，Supply 通常不需要 decimals 转换
	formattedSupply := ""
	if token.Type == "ERC721" {
		formattedSupply = token.TotalSupply
	} else {
		formattedSupply = s.formatWei(token.TotalSupply, token.Decimals)
	}

	return &TokenOverviewResponse{
		Name:           token.Name,
		Symbol:         token.Symbol,
		TokenType:      token.Type,
		MaxTotalSupply: formattedSupply,
		TransfersCount: data["transfers_count"].(int64),
		HoldersCount:   data["holders_count"].(int64),
		Decimals:       token.Decimals,
	}, nil
}

// 代币转账列表 (复用之前为合约详情写的逻辑)
func (s *Service) GetTokenDetailTransfers(chainID int, address string, page, pageSize int) ([]TokenTransferItem, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 获取强类型原始数据 (复用之前定义的 TokenTransferScanResult)
	rawList, total, err := repo.GetContractTokenTransfers(chainID, address, "all", page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)


	var resp []TokenTransferItem
	for _, item := range rawList {
		val := ""
		if strings.Contains(strings.ToUpper(item.TType), "721") {
			val = "" // 按照你的需求，NFT 的 Value 传空
		} else {
			val = s.formatWei(item.Amount, item.Decimals)
		}
		fromID := identities[strings.ToLower(item.FromAddress)]
		toID := identities[strings.ToLower(item.ToAddress)]

		resp = append(resp, TokenTransferItem{
			Hash:    item.Hash,
			Time:    item.Timestamp.Unix(),
			Method:  item.Method,
			From:    fromID,
			To:      toID,
			Value:   val,
			TokenID: item.TokenID,
		})
	}
	return resp, total, nil
}

func (s *Service) GetTokenFullDetails(chainID int, address string, page, pageSize int) (*TokenFullDetailsResponse, error) {
	// 1. 获取顶部统计信息
	overview, err := s.GetTokenDetailOverview(chainID, address)
	if err != nil {
		return nil, err
	}

	// 2. 获取底部分页列表信息 (复用你之前的 GetTokenDetailTransfers 逻辑)
	list, total, err := s.GetTokenDetailTransfers(chainID, address, page, pageSize)
	if err != nil {
		return nil, err
	}

	// 3. 组装聚合响应
	resp := &TokenFullDetailsResponse{
		Overview: overview,
	}
	resp.Transfers.Items = list
	resp.Transfers.Total = total
	resp.Transfers.Page = page
	resp.Transfers.PageSize = pageSize
	resp.Transfers.TotalPage = (total + int64(pageSize) - 1) / int64(pageSize)

	return resp, nil
}

func (s *Service) GetTokenHolders(chainID int, address string, page, pageSize int) ([]TokenHolderResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 获取原始持仓数据
	rawList, total, err := repo.GetTokenHolders(chainID, address, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var allAddrs []string
	for _, t := range rawList {
		allAddrs = append(allAddrs, t.Address)

	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []TokenHolderResponse
	for i, item := range rawList {
		// --- A. 格式化持有数量 ---
		quantity := s.formatWei(item.Balance, item.Decimals)

		// --- B. 计算百分比 (Balance / TotalSupply * 100) ---
		percentage := "0.00%"
		balBI, _ := new(big.Int).SetString(item.Balance, 10)
		supplyBI, _ := new(big.Int).SetString(item.TotalSupply, 10)

		if supplyBI != nil && supplyBI.Sign() > 0 {
			// 使用 big.Float 进行精确除法
			balF := new(big.Float).SetInt(balBI)
			supplyF := new(big.Float).SetInt(supplyBI)

			// 计算: (bal / supply) * 100
			resF := new(big.Float).Quo(balF, supplyF)
			resF.Mul(resF, big.NewFloat(100))

			// 格式化为 2 位小数
			percentage = fmt.Sprintf("%.2f%%", resF)
		}

		AddrsID :=identities[strings.ToLower(item.Address)]

		// --- C. 组装结果 ---
		resp = append(resp, TokenHolderResponse{
			Rank:       ((page - 1) * pageSize) + i + 1, // 计算排名
			Address:    AddrsID,
			Quantity:   quantity,
			Percentage: percentage,
		})
	}

	return resp, total, nil
}

func (s *Service) GetContractCode(chainID int, address string) (*ContractCodeResponse, error) {
	// 1. 获取数据库连接和【链配置】
	// 注意：我把变量名从 client 改成了 cfg，因为它只是配置
	db, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}

	// 2. 核心修复：根据配置里的 RPC 地址，手动拨号创建一个真正的客户端
	// 需要 import "github.com/ethereum/go-ethereum/ethclient"
	realClient, err := ethclient.Dial(cfg.RPC)
	if err != nil {
		return nil, fmt.Errorf("无法连接到该链的 RPC 节点: %v", err)
	}
	// 现在 realClient 是真正的连接对象，可以执行 Close() 了
	defer realClient.Close()

	addrLower := strings.ToLower(address)

	// 3. 从数据库读取已有的合约信息
	var contract model.Contract
	db.Table(fmt.Sprintf("chain_%d.contracts", chainID)).Where("address = ?", addrLower).First(&contract)

	// 4. 使用 realClient 实时从链上获取 Deployed Bytecode (Runtime Code)
	onchainCode, err := realClient.CodeAt(context.Background(), common.HexToAddress(address), nil)
	if err != nil {
		log.Printf("[%d] 获取字节码失败 %s: %v", chainID, address, err)
	}
	deployedBytecode := "0x" + common.Bytes2Hex(onchainCode)

	// 5. 获取 Contract Creation Code (部署交易的 InputData)
	creationCode := ""
	if contract.DeployTxHash != "" {
		var deployTx model.Transaction
		err := db.Table(fmt.Sprintf("chain_%d.transactions", chainID)).
			Where("hash = ?", contract.DeployTxHash).
			Select("input_data").
			First(&deployTx).Error
		if err == nil {
			creationCode = deployTx.InputData
		}
	}

	// 6. 判断是否已验证
	isVerified := false
	if contract.VerifiedAt != nil && !contract.VerifiedAt.IsZero() {
		isVerified = true
	}

	return &ContractCodeResponse{
		IsVerified:       isVerified,
		ContractName:     contract.Name,
		CompilerVersion:  contract.CompilerVersion,
		Optimization:     contract.Optimization,
		CreationCode:     creationCode,     // Contract creation code
		DeployedBytecode: deployedBytecode, // Deployed bytecode
		SourceCode:       contract.SourceCode,
		ABI:              contract.ABI,
		ConstructorArgs:  contract.ConstructorArgs,
		EVMVersion:       contract.EVMVersion,
	}, nil
}

func (s *Service) UniversalSearch(chainID int, query string) (*SearchResponse, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}

	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("search query is empty")
	}

	// 1. 判断是否为区块高度 (纯数字)
	if isNumeric(q) {
		return &SearchResponse{Type: "block", Target: q, ChainID: chainID}, nil
	}

	// 2. 判断是否为 Hash (0x + 64位 = 66位)
	if len(q) == 66 && strings.HasPrefix(q, "0x") {
		// 优先查交易表
		var txCount int64
		db.Table(fmt.Sprintf("chain_%d.transactions", chainID)).Where("hash = ?", strings.ToLower(q)).Count(&txCount)
		if txCount > 0 {
			return &SearchResponse{Type: "transaction", Target: strings.ToLower(q), ChainID: chainID}, nil
		}

		// 没找到则查区块哈希
		var blockCount int64
		db.Table(fmt.Sprintf("chain_%d.blocks", chainID)).Where("hash = ?", strings.ToLower(q)).Count(&blockCount)
		if blockCount > 0 {
			// 如果查到是区块哈希，Target 建议返回高度，方便前端统一路由
			var b model.Block
			db.Table(fmt.Sprintf("chain_%d.blocks", chainID)).Where("hash = ?", strings.ToLower(q)).First(&b)
			return &SearchResponse{Type: "block", Target: fmt.Sprintf("%d", b.Height), ChainID: chainID}, nil
		}
	}

	// 3. 判断是否为地址 (0x + 40位 = 42位)
	if len(q) == 42 && strings.HasPrefix(q, "0x") {
		addrLower := strings.ToLower(q)

		// A. 优先检查是否为已识别的【代币合约】
		var tokenCount int64
		db.Table(fmt.Sprintf("chain_%d.tokens", chainID)).Where("address = ?", addrLower).Count(&tokenCount)
		if tokenCount > 0 {
			return &SearchResponse{Type: "token", Target: addrLower, ChainID: chainID}, nil
		}

		// B. 检查是否为【普通合约】
		var contractCount int64
		db.Table(fmt.Sprintf("chain_%d.contracts", chainID)).Where("address = ?", addrLower).Count(&contractCount)
		if contractCount > 0 {
			return &SearchResponse{Type: "contract", Target: addrLower, ChainID: chainID}, nil
		}

		// C. 默认为【普通地址】
		return &SearchResponse{Type: "address", Target: addrLower, ChainID: chainID}, nil
	}

	// 4. 判断是否为代币符号 (Symbol 搜索)
	if len(q) < 10 {
		var token model.Token
		err := db.Table(fmt.Sprintf("chain_%d.tokens", chainID)).
			Where("symbol = ? OR name ILIKE ?", strings.ToUpper(q), "%"+q+"%").
			Limit(5).
			Order("holders_count DESC, transfers_count DESC").
			Find(&token).Error
		if err == nil {
			return &SearchResponse{Type: "token", Target: token.Address, ChainID: chainID}, nil
		}
	}

	return nil, errors.New("no result found")
}

// 辅助工具：判断字符串是否为纯数字
func isNumeric(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}
