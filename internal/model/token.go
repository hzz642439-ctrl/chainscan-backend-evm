package model

import (
	"time"
)

// Token 代币元数据表
type Token struct {
	ChainID         int       `gorm:"primaryKey;autoIncrement:false"`
	Address         string    `gorm:"primaryKey;type:char(42)"`
	Name            string    `gorm:"type:varchar(100)"`
	Symbol          string    `gorm:"type:varchar(20)"`
	Decimals        int       `gorm:"default:18"`
	TotalSupply     string    `gorm:"type:numeric"`
	Type            string    `gorm:"type:varchar(10);default:'ERC20'"` // ERC20, ERC721
	Price      		string 	  `gorm:"type:numeric;default:'0'"`     // 改为 string                        // 价格（手动更新或DEX同步）
	MarketCap   	string    `gorm:"type:numeric;default:'0'"` // 存储总市值
	Verified        bool      `gorm:"default:false"`
	UpdatedAt       time.Time
}

// TokenBalance 代币余额表 (用于统计 Holder 数和持仓排名)
type TokenBalance struct {
	ChainID      int    `gorm:"primaryKey;autoIncrement:false;uniqueIndex:idx_token_owner"`
	TokenAddress string `gorm:"primaryKey;type:char(42);uniqueIndex:idx_token_owner"`
	OwnerAddress string `gorm:"primaryKey;type:char(42);uniqueIndex:idx_token_owner"`
	Balance      string `gorm:"type:numeric;index"` // 余额 > 0 则是有效 Holder
	UpdatedAt    time.Time
}

type TokenTransfer struct {
	ID              uint64    `gorm:"primaryKey"`
	ChainID         int       `gorm:"index"`
	Hash            string    `gorm:"type:char(66);index"`
	BlockHeight     uint64    `gorm:"index"`
	Method          string    `gorm:"type:varchar(20)"`    // 从主交易继承的方法名
	FromAddress     string    `gorm:"type:char(42);index"`
	ToAddress       string    `gorm:"type:char(42);index"`
	ContractAddress string    `gorm:"type:char(42);index"` // 代币合约地址
	Amount          string    `gorm:"type:numeric"`        // ERC-20 数量
	TokenID         string    `gorm:"type:varchar(80)"`    // NFT 的 Token ID
	Timestamp       time.Time `gorm:"index"`
}