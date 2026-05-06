package model

import "time"

type Log struct {
	ID              uint64    `gorm:"primaryKey"`
	ChainID         int       `gorm:"index"`
	TxHash          string    `gorm:"type:char(66);index"` // 关联交易
	BlockHeight     uint64    `gorm:"index"`
	LogIndex        uint      `gorm:"index"`               // 在区块/交易中的索引
	Address         string    `gorm:"type:char(42);index"` // 抛出事件的合约地址
	
	// Topics
	Topic0          string    `gorm:"type:char(66);index"` // 事件签名 Hash
	Topic1          string    `gorm:"type:char(66)"`
	Topic2          string    `gorm:"type:char(66)"`
	Topic3          string    `gorm:"type:char(66)"`
	BlockIndex      uint      `gorm:"index"`	    
	Data            string    `gorm:"type:text"`           // 非索引数据
	Timestamp       time.Time `gorm:"index"`
}

type TxBalanceChange struct {
	TxHash         string `gorm:"column:tx_hash;index"` // 加上 index 标签
    Address         string `gorm:"column:address;index"` // 地址也建议加索引，方便以后做地址详情页
	BeforeValue 	string 	  `gorm:"column:before_value"`
	AfterValue  	string 	  `gorm:"column:after_value"`
	ChangeValue 	string	  `gorm:"column:change_value"`
	AssetSymbol	 	string 	  `gorm:"column:asset_symbol"`
	AssetType   	string 	  `gorm:"column:asset_type"`
	TokenID     string `gorm:"column:token_id"`     // NFT 专用
    ContractAddress string `gorm:"column:contract_address"` // 代币合约地址
}