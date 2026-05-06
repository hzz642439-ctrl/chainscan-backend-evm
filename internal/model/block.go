package model

import (
	"time"
)

type Block struct {
	ChainID    int    `gorm:"primaryKey:autoIncrement:false"`
	Height     uint64 `gorm:"primaryKey;autoIncrement:false"`
	Hash       string `gorm:"type:char(66);uniqueIndex"`
	ParentHash string `gorm:"type:char(66)"`
	Miner      string `gorm:"type:char(42);index"`
	//交易相关
	TxCount int `gorm:"column:tx_count"`

	//Gas与费用相关
	Size            uint64  `gorm:"column:size"`
	GasLimit        string  `gorm:"type:numeric"`
	GasUsed         string  `gorm:"type:numeric"`
	BaseFee         string  `gorm:"type:numeric;column:base_fee"`
	BurntFees       string  `gorm:"type:numeric;column:burnt_fees"`
	GasTargetChange float64 `gorm:"type:numeric"`
	//奖励相关

	BlockReward string `gorm:"type:numeric"`
	Nonce       string `gorm:"type:varchar(66);default:'0x0000000000000000'"` // 增加 Nonce 字段

	Timestamp time.Time `gorm:"index"`
	CreatedAt time.Time
}

type Transaction struct {
	ChainID     int    `gorm:"primaryKey:autoIncrement:false"`
	Hash        string `gorm:"primaryKey:type:char(66)"`
	BlockHeight uint64 `gorm:"index"`

	FromAddress string `gorm:"type:char(42);index"`
	ToAddress   string `gorm:"type:char(42);index"`

	Value            string `gorm:"type:numeric"`
	Nonce            uint64
	TransactionIndex uint

	//Gas详情
	GasPrice string `gorm:"type:numeric"`
	GasLimit uint64
	GasUsed  uint64
	//状态
	// --- EIP-1559 新增 ---
	MaxFee         string `gorm:"type:numeric"` // Max Fee per Gas
	MaxPriorityFee string `gorm:"type:numeric"` // Max Priority Fee per Gas

	// --- 失败详情 ---
	RevertReason string `gorm:"type:text"` // 失败原因

	Status    int    `gorm:"type:smallint"`
	InputData string `gorm:"type:text"`

	TxType uint8  `gorm:"type:smallint"`
	Method string `gorm:"type:varchar(20)"`

	IsVerified bool `gorm:"default:false;index"` // 是否已验证源码

	Timestamp time.Time `gorm:"index"`
}

type InternalTransaction struct {
	ID          uint64 `gorm:"primaryKey"`
	ChainID     int    `gorm:"index"`
	ParentHash  string `gorm:"type:char(66);index"`
	BlockHeight uint64 `gorm:"index"`
	Type        string `gorm:"type:varchar(20)"`
	FromAddress string `gorm:"type:char(42)"`
	ToAddress   string `gorm:"type:char(42)"`
	Value       string `gorm:"type:numeric"`
	GasLimit    uint64
	GasUsed     uint64
	CallIndex   int       `gorm:"type:int"` // 新增：单笔交易内的执行顺序 (0, 1, 2...)
	Timestamp   time.Time `gorm:"index"`
	Status      int       `gorm:"type:smallint;default:1"` // 1: Success, 0: Fail
}

type Address struct {
	// 这里的 uniqueIndex:idx_chain_addr 确保了 GORM 会创建对应的唯一索引
	ChainID          int       `gorm:"primaryKey;autoIncrement:false;uniqueIndex:idx_chain_addr"`
	Address          string    `gorm:"primaryKey;type:char(42);uniqueIndex:idx_chain_addr"`
	Balance          string    `gorm:"type:numeric;index:idx_balance"`
	TxCount          uint64    `gorm:"default:0"`
	IsContract       bool      `gorm:"column:is_contract;default:false"` // 明确指定列名
	TransferCount    uint64    `gorm:"default:0"`                        // 代币转账笔数
	GasConsumed      uint64    `gorm:"default:0"`                        // 累计消耗 Gas
	astUpdatedBlock  uint64    `gorm:"default:0"`
	IsVerified       bool      `gorm:"column:is_verified;default:false"`
	UpdatedAt        time.Time `gorm:"index"`
	LastUpdatedBlock uint64    `gorm:"column:last_updated_block;default:0"`
}

type Contract struct {
	ChainID int    `gorm:"primaryKey;autoIncrement:false"`
	Address string `gorm:"primaryKey;type:char(42)"`
	Name    string `gorm:"type:varchar(100)"`

	// --- 部署元数据 ---
	Creator      string    `gorm:"type:char(42);index"`
	DeployTxHash string    `gorm:"type:char(66)"`
	BlockHeight  uint64    `gorm:"index"`
	Timestamp    time.Time `gorm:"index"`

	// --- 验证配置 (Settings) ---
	CompilerVersion  string `gorm:"type:varchar(50)"`
	Language         string `gorm:"type:varchar(20);default:'Solidity'"`
	Optimization     bool   `gorm:"default:false"`
	OptimizationRuns int    `gorm:"default:200"`

	// 【核心修复：添加以下两个字段】
	ConstructorArgs string `gorm:"type:text"` // 构造函数参数
	EVMVersion      string `gorm:"column:evm_version;type:varchar(50);default:'default'"`

	LicenseType string `gorm:"type:varchar(50)"`
	SourceCode  string `gorm:"type:text"`
	ABI         string `gorm:"type:text"`
	TokenType   string `gorm:"type:varchar(20);index"`

	// 注意：VerifiedAt 建议用指针，允许数据库存 NULL
	VerifiedAt *time.Time `gorm:"index"`
}

type Deposit struct {
	ID             uint64    `gorm:"primaryKey"`
	ChainID        int       `gorm:"index"`
	Hash           string    `gorm:"type:char(66);index"`
	BlockHeight    uint64    `gorm:"index"`
	Timestamp      time.Time `gorm:"index"`
	Value          string    `gorm:"type:numeric"`
	DepositAddress string    `gorm:"type:char(42);index"`
	PublicKey      string    `gorm:"type:text"`
	Signature      string    `gorm:"type:text"`
	Status         int       `gorm:"type:smallint"`
}

// Withdrawal 提款模型
type Withdrawal struct {
	ID             uint64    `gorm:"primaryKey"`
	ChainID        int       `gorm:"index"`
	Index          uint64    `gorm:"index"` // 提款本身的序号
	ValidatorIndex uint64    `gorm:"index"` // 验证者序号
	BlockHeight    uint64    `gorm:"index"`
	ToAddress      string    `gorm:"type:char(42);index"`
	Value          string    `gorm:"type:numeric"`
	Timestamp      time.Time `gorm:"index"`
}

// -----------------------------------------------非数据库表设计结构体
// GlobalChainStats 用于首页全网数据统计的结构体
type GlobalChainStats struct {
	TotalBlocks    int64 `json:"total_blocks"`
	TotalTxns      int64 `json:"total_txns"`
	TotalAddresses int64 `json:"total_addresses"` // 仅普通钱包 (is_contract = false)
	TotalContracts int64 `json:"total_contracts"` // 仅合约地址 (is_contract = true)
}
type HomePageStatsResponse struct {
	// 基础统计 (之前已有的)
	TotalBlocks    int64 `json:"total_blocks"`
	TotalTxns      int64 `json:"total_txns"`
	TotalAddresses int64 `json:"total_addresses"`

	// 24h 统计 (新增)
	DailyTxVolume   int64   `json:"daily_tx_volume"`   // 24h 交易量
	TxGrowthPct     float64 `json:"tx_growth_pct"`     // 交易增长百分比
	DailyBlockCount int64   `json:"daily_block_count"` // 24h 区块数
	BlockGrowthPct  float64 `json:"block_growth_pct"`  // 区块增长百分比

	// 实时指标
	AvgBlockTime   float64 `json:"avg_block_time"`   // 平均出块时间 (秒)
	CurrentBaseFee string  `json:"current_base_fee"` // 基础费用 (ETH)
	BaseFeeGwei    string  `json:"base_fee_gwei"`    // 基础费用 (Gwei)
}



// AddressIdentity 统一的地址身份标识结构
type AddressIdentity struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`   // 代币名或合约名
	Symbol  string `json:"symbol,omitempty"` // 仅代币有
	Type    string `json:"type"`             // "token", "contract", "address"
}
