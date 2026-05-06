package model
import (

	"time"
)
type ChainConfig struct{
	ID				  int		    `gorm:"primaryKey:autoIncrement:false"`
	Name        	  string        `gorm:"size:100;not null"`
	RPC   			  string  	    `gorm:"size:255;not null"`
	Symbol  		  string  	    `gorm:"size:20"`
	IsActive 		  bool 			`gorm:"default:true"`			
	ChainSeries 	  string        `gorm:"type:varchar(20);default:'EVM'"`
	Decimals 		  int   		`gorm:"default:18"`
	 // 是否开启质押功能（存款/提款标签页是否显示）
    EnableStaking     bool  	    `gorm:"default:false"` 
    
    // 存款合约地址（如果为空，则默认不扫描存款）
    DepositContract   string 	`gorm:"type:char(42);default:''"`
    // 存款事件的 Topic0
    DepositTopic      string 	`gorm:"type:char(66);default:'0x649bbc62d0e31342afea4d5d5d5d5d5d5d5d5d5d5d5d5d5d5d5d5d5d5d5d5d5d'"`

    // 提款功能开关（有些链支持存款但还没到上海升级高度）
    EnableWithdrawal  bool   	`gorm:"default:false"`
	
	 // 价格策略配置
    EnablePrice       bool   `gorm:"default:false"`           // 总开关
    PriceApiUrl       string `gorm:"type:varchar(255)"`       // 外部API地址 (如 CoinGecko)
    DexRouterAddress  string `gorm:"type:char(42)"`          // DEX 路由地址 (如 Uniswap Router)
    DexFactoryAddress string `gorm:"type:char(42)"`         // DEX 工厂地址 (用于找交易对)

	StaticBlockReward string `gorm:"type:numeric;default:'0'"`

		// 使用 uint64 匹配区块高度类型
	StartBlockNumber  uint64 `gorm:"column:start_block_number;default:0"` 


	CreatedAt time.Time
	UpdatedAt time.Time
}

func (ChainConfig) TableName() string{
	return "public.chain_config"
}

type AddChainRequest struct {
	ID                int    `json:"id" binding:"required"`
	Name              string `json:"name" binding:"required"`
	RPC               string `json:"rpc" binding:"required"`
	Symbol            string `json:"symbol" binding:"required"`
	ChainSeries       string `json:"chain_series" binding:"required"`
	Decimals          int    `json:"decimals"`
	// 新增：起始扫描高度
	StartBlockNumber  uint64 `json:"start_block_number"` 
}
