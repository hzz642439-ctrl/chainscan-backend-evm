package blockchain

import (
	"chainscan-backend-evm/internal/model"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TokenBalanceScanResult struct {
	RawBalance   string `gorm:"column:raw_balance"`
	TokenAddress string `gorm:"column:token_address"`
	Name         string `gorm:"column:name"`
	Symbol       string `gorm:"column:symbol"`
	Decimals     int    `gorm:"column:decimals"`
	TType        string `gorm:"column:t_type"`
}

type TxTokenTransferScanResult struct {
	FromAddress     string `gorm:"column:from_address"`
	ToAddress       string `gorm:"column:to_address"`
	ContractAddress string `gorm:"column:contract_address"`
	Amount          string `gorm:"column:amount"` // 核心：强制 string
	TokenID         string `gorm:"column:token_id"`
	TokenName       string `gorm:"column:token_name"` // 关联 tokens 表
	Symbol          string `gorm:"column:symbol"`     // 关联 tokens 表
	Decimals        int    `gorm:"column:decimals"`   // 关联 tokens 表
	TokenType       string `gorm:"column:token_type"` // 关联 tokens 表
}

// TokenTransferScanResult 专门用于强类型读取代币转移数据
type TokenTransferScanResult struct {
	Hash            string    `gorm:"column:hash"`
	FromAddress     string    `gorm:"column:from_address"`
	ToAddress       string    `gorm:"column:to_address"`
	ContractAddress string    `gorm:"column:contract_address"`
	Amount          string    `gorm:"column:amount"` // 字符串类型，杜绝科学计数法
	TokenID         string    `gorm:"column:token_id"`
	Method          string    `gorm:"column:method"` // 必须加上，解决之前的报错
	BlockHeight     uint64    `gorm:"column:block_height"`
	Timestamp       time.Time `gorm:"column:timestamp"`
	// 关联 tokens 表的字段
	TokenName string `gorm:"column:token_name"`
	Symbol    string `gorm:"column:symbol"`
	Decimals  int    `gorm:"column:decimals"`
	TType     string `gorm:"column:t_type"` // 对应 SQL 里的别名 t_type
}

// GlobalTokenTransferScanResult 专门用于格式化输出全局代币转账列表
type GlobalTokenTransferScanResult struct {
	Hash        string    `gorm:"column:hash"`
	Method      string    `gorm:"column:method"`
	BlockHeight uint64    `gorm:"column:block_height"`
	Timestamp   time.Time `gorm:"column:timestamp"`
	FromAddress string    `gorm:"column:from_address"`
	ToAddress   string    `gorm:"column:to_address"`
	Amount      string    `gorm:"column:amount"` // 核心：强制存为字符串
	TokenID     string    `gorm:"column:token_id"`
	TokenName   string    `gorm:"column:token_name"`
	Symbol      string    `gorm:"column:symbol"`
	Decimals    int       `gorm:"column:decimals"`
	TType       string    `gorm:"column:t_type"` // 代币类型
}

// UnifiedActivityScanResult 专门用于强类型读取聚合查询结果
type UnifiedActivityScanResult struct {
	Hash        string    `gorm:"column:hash"`
	BlockHeight uint64    `gorm:"column:block_height"`
	Timestamp   time.Time `gorm:"column:timestamp"`
	FromAddress string    `gorm:"column:from_address"`
	ToAddress   string    `gorm:"column:to_address"`
	Value       string    `gorm:"column:value"` // 核心：强制存为字符串，杜绝 e+19
	Symbol      string    `gorm:"column:symbol"`
	Type        string    `gorm:"column:type"`
	Action      string    `gorm:"column:action"`
	TokenID     string    `gorm:"column:token_id"`
	Status      int32     `gorm:"column:status"`
	Decimals    int32     `gorm:"column:decimals"`
	Contract    string    `gorm:"column:contract"`
}

// InternalTxScanResult 专门用于从数据库读取内部交易数据，防止 float64 转换
type InternalTxScanResult struct {
	ParentHash  string    `gorm:"column:parent_hash"` // 主交易哈希
	Type        string    `gorm:"column:type"`        // Call, Create, Reward, Suicide
	BlockHeight uint64    `gorm:"column:block_height"`
	Timestamp   time.Time `gorm:"column:timestamp"`
	FromAddress string    `gorm:"column:from_address"`
	ToAddress   string    `gorm:"column:to_address"`
	Value       string    `gorm:"column:value"`      // 强制 string 读取，杜绝 e+19
	Status      int       `gorm:"column:status"`     // 1: 成功, 0: 失败
	CallIndex   int       `gorm:"column:call_index"` // 执行顺序
}

type TokenHolderScanResult struct {
	Address     string `gorm:"column:owner_address"`
	Balance     string `gorm:"column:balance"`      // 原始 Wei 字符串
	TotalSupply string `gorm:"column:total_supply"` // 该币种的总供应量
	Decimals    int    `gorm:"column:decimals"`
}

type Repository struct {
	db *gorm.DB // 注意：这里的 db 应该是对应系列库的连接（如 chainscan_evm）
}

type TxQueryResult struct {
	model.Transaction      // 嵌入原始的交易模型
	HasToken          bool `gorm:"column:has_token"` // 扩展字段：标记是否含有代币转账
}

// ContractBalanceHistoryScanResult 强类型读取余额变动数据
type ContractBalanceHistoryScanResult struct {
	BlockHeight uint64    `gorm:"column:block_height"`
	TxHash      string    `gorm:"column:tx_hash"`
	Timestamp   time.Time `gorm:"column:timestamp"`
	AfterValue  string    `gorm:"column:after_value"`  // 交易后的余额 (OBC/ETH)
	ChangeValue string    `gorm:"column:change_value"` // 本次变动值 (Delta)
}

type GlobalChainStats struct {
	TotalBlocks    int64 `json:"total_blocks"`
	TotalTxns      int64 `json:"total_txns"`
	TotalAddresses int64 `json:"total_addresses"`
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetDB() *gorm.DB {
	return r.db
}
// 辅助函数：生成带 Schema 的区块表名
func (r *Repository) blockTable(chainID int) string {
	return fmt.Sprintf("chain_%d.blocks", chainID)
}

// 辅助函数：生成带 Schema 的交易表名
func (r *Repository) txTable(chainID int) string {
	return fmt.Sprintf("chain_%d.transactions", chainID)
}

// 辅助函数：生成内部交易表名（如 chain_555555555.internal_transactions）
func (r *Repository) internalTxTable(chainID int) string {
	return fmt.Sprintf("chain_%d.internal_transactions", chainID)
}

func (r *Repository) withdrawalTable(chainID int) string {
	return fmt.Sprintf("chain_%d.withdrawals", chainID)
}

func (r *Repository) depositTable(chainID int) string {
	return fmt.Sprintf("chain_%d.deposits", chainID)
}

// SaveBlock 扫描器调用：一站式保存区块、交易、提款和存款
func (r *Repository) SaveBlock(block *model.Block, txs []model.Transaction, withdrawals []model.Withdrawal, deposits []model.Deposit, tokenTxs []model.TokenTransfer, logs []model.Log) error {
	if block == nil {
		return fmt.Errorf("block data is nil")
	}

	// 1. 性能优化：如果该块非常干净（没有交易、没有提款、没有存款）
	// 直接单表插入区块，不需要开启重量级的数据库事务，减少网络往返和磁盘IO
	if len(txs) == 0 && len(withdrawals) == 0 && len(deposits) == 0 && len(tokenTxs) == 0 {
		return r.db.Table(r.blockTable(block.ChainID)).
			Clauses(clause.OnConflict{DoNothing: true}). // 幂等处理：防止重复高度报错
			Create(block).Error
	}

	// 2. 开启事务：保证“一个区块及其附属数据”要么全成，要么全败
	return r.db.Transaction(func(dbTx *gorm.DB) error {
		// A. 保存区块
		if err := dbTx.Table(r.blockTable(block.ChainID)).
			Clauses(clause.OnConflict{DoNothing: true}).
			Create(block).Error; err != nil {
			return err
		}

		// B. 批量保存普通交易
		if len(txs) > 0 {
			if err := dbTx.Table(r.txTable(block.ChainID)).
				Clauses(clause.OnConflict{DoNothing: true}).
				Create(&txs).Error; err != nil {
				return err
			}
		}

		// C. 批量保存系统提款 (Withdrawals)
		if len(withdrawals) > 0 {
			if err := dbTx.Table(r.withdrawalTable(block.ChainID)).
				Clauses(clause.OnConflict{DoNothing: true}).
				Create(&withdrawals).Error; err != nil {
				return err
			}
		}

		// D. 批量保存合约存款 (Deposits)
		if len(deposits) > 0 {
			if err := dbTx.Table(r.depositTable(block.ChainID)).
				Clauses(clause.OnConflict{DoNothing: true}).
				Create(&deposits).Error; err != nil {
				return err
			}
		}

		if len(tokenTxs) > 0 {
			tTable := fmt.Sprintf("chain_%d.token_transfers", block.ChainID)
			if err := dbTx.Table(tTable).Clauses(clause.OnConflict{DoNothing: true}).Create(&tokenTxs).Error; err != nil {
				return err
			}
		}
		if len(logs) > 0 {
			lTable := fmt.Sprintf("chain_%d.logs", block.ChainID)
			if err := dbTx.Table(lTable).Clauses(clause.OnConflict{DoNothing: true}).Create(&logs).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// GetLastBlockHeight 扫描器启动时调用：获取当前数据库最高高度
func (r *Repository) GetLastBlockHeight(chainID int) (uint64, error) {
	var block model.Block
	// 明确指定从哪个 Schema 的 blocks 表查
	err := r.db.Table(r.blockTable(chainID)).
		Select("height").
		Order("height desc").
		First(&block).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return 0, nil
		}
		return 0, err
	}
	return block.Height, nil
}

// GetBlocks 分页查询区块，增加返回 total 总记录数
func (r *Repository) GetBlocks(chainID int, page, size int) ([]model.Block, int64, error) {
	var blocks []model.Block
	var total int64
	tableName := r.blockTable(chainID)

	// 1. 先统计总行数
	if err := r.db.Table(tableName).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 2. 再执行分页查询
	err := r.db.Table(tableName).
		Order("height desc").
		Limit(size).
		Offset((page - 1) * size).
		Find(&blocks).Error

	return blocks, total, err
}

func (r *Repository) GetBlockStats(chainID int) (latest uint64, totalReward string, avgTime float64, avgUtil float64, err error) {
	tableName := r.blockTable(chainID)

	// 1. 首先获取最新块的高度和时间戳（作为锚点）
	var lastBlock struct {
		Height    uint64
		Timestamp time.Time
	}
	// 按高度倒序取第 1 条
	err = r.db.Table(tableName).
		Select("height, timestamp").
		Order("height desc").
		Limit(1).
		Scan(&lastBlock).Error

	if err != nil {
		return 0, "0", 0, 0, err
	}

	latest = lastBlock.Height
	// 如果数据库一条数据都没有，直接返回
	if latest == 0 && lastBlock.Timestamp.IsZero() {
		return 0, "0", 0, 0, nil
	}

	// 2. 计算锚点：以最新块的时间往前推 24 小时
	anchorTime := lastBlock.Timestamp
	startTime := anchorTime.Add(-24 * time.Hour)

	// 3. 在 [startTime, anchorTime] 这个逻辑窗口内计算统计数据
	// 计算平均利用率和总奖励
	err = r.db.Table(tableName).
		Where("timestamp >= ? AND timestamp <= ?", startTime, anchorTime).
		Select(`
			COALESCE(AVG(CAST(gas_used AS NUMERIC) / NULLIF(CAST(gas_limit AS NUMERIC), 0) * 100), 0),
			COALESCE(SUM(CAST(block_reward AS NUMERIC)), '0')
		`).
		Row().Scan(&avgUtil, &totalReward)

	if err != nil {
		return
	}

	// 4. 在同一个窗口内计算平均块时间
	var timeStats struct {
		MaxTs float64
		MinTs float64
		Count int64
	}
	err = r.db.Table(tableName).
		Where("timestamp >= ? AND timestamp <= ?", startTime, anchorTime).
		Select(`
			COALESCE(EXTRACT(EPOCH FROM MAX(timestamp)), 0), 
			COALESCE(EXTRACT(EPOCH FROM MIN(timestamp)), 0), 
			COUNT(*)
		`).
		Row().Scan(&timeStats.MaxTs, &timeStats.MinTs, &timeStats.Count)

	if err == nil && timeStats.Count > 1 {
		// 平均时间 = 时间跨度 / (块数 - 1)
		avgTime = (timeStats.MaxTs - timeStats.MinTs) / float64(timeStats.Count-1)
	}

	return
}

func (r *Repository) GetBlockByHeight(chainID int, height uint64) (*model.Block, error) {
	var block model.Block
	// 依然使用 Table() 模式确保多 Schema 安全
	err := r.db.Table(r.blockTable(chainID)).
		Where("height = ?", height).
		First(&block).Error

	if err != nil {
		return nil, err
	}
	return &block, nil
}

// GetTransactionsList 修改返回值类型为 []TxQueryResult
func (r *Repository) GetTransactionsList(chainID int, page, size int) ([]TxQueryResult, int64, error) {
	var results []TxQueryResult
	var total int64
	txTable := r.txTable(chainID)
	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)

	// 1. 查总数
	r.db.Table(txTable).Count(&total)

	// 2. 联表查询
	err := r.db.Table(txTable + " as t").
		Select("t.*, (SELECT count(*) > 0 FROM " + ttTable + " WHERE hash = t.hash) as has_token").
		Order("block_height desc").
		Limit(size).Offset((page - 1) * size).
		Scan(&results).Error

	return results, total, err
}
func (r *Repository) CheckHasTokenTransfers(chainID int, hashes []string) (map[string]bool, error) {
	if len(hashes) == 0 {
		return nil, nil
	}

	var results []string
	tableName := fmt.Sprintf("chain_%d.token_transfers", chainID)

	// 查询这些 Hash 在 token_transfers 表中是否存在（去重查询）
	r.db.Table(tableName).
		Where("hash IN ?", hashes).
		Distinct("hash").
		Pluck("hash", &results)

	// 转换为 Map 方便 Service 高速查找
	m := make(map[string]bool)
	for _, h := range results {
		m[h] = true
	}
	return m, nil
}

func (r *Repository) GetTxStats(chainID int) (totalTxs int64, totalFeeWei string, err error) {
	tableName := r.txTable(chainID)
	blockTable := r.blockTable(chainID)

	var lastTime time.Time
	r.db.Table(blockTable).Select("timestamp").Order("height desc").Limit(1).Scan(&lastTime)
	if lastTime.IsZero() {
		return 0, "0", nil
	}
	startTime := lastTime.Add(-24 * time.Hour)
	err = r.db.Table(tableName).
		Where("timestamp >= ? and timestamp <=?", startTime, lastTime).
		Select(`COUNT(*),
					COALESCE(SUM(CAST(gas_used AS NUMERIC) * CAST(gas_price AS NUMERIC)),'0')			   
				   `).
		Row().Scan(&totalTxs, &totalFeeWei)
	return
}

func (r *Repository) SaveInternalTxs(chainID int, txs []model.InternalTransaction) error {
	if len(txs) == 0 {
		return nil
	}
	tableName := fmt.Sprintf("chain_%d. internal_transactions", chainID)
	return r.db.Table(tableName).Create(&txs).Error
}

func (r *Repository) GetInternalTxsList(chainID int, page, size int) ([]model.InternalTransaction, int64, error) {
	var txs []model.InternalTransaction
	var total int64
	tableName := r.internalTxTable(chainID) // 使用之前定义的辅助函数获取表名

	// 1. 先统计该链下的内部交易总笔数
	if err := r.db.Table(tableName).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 2. 执行分页查询
	err := r.db.Table(tableName).
		// 之前讨论过，内部交易建议按高度倒序，同块内按 call_index 升序
		Order("block_height desc, call_index asc").
		Limit(size).
		Offset((page - 1) * size).
		Find(&txs).Error

	return txs, total, err
}
func (r *Repository) GetInternalTxsByParent(chainID int, parentHash string) ([]model.InternalTransaction, error) {
	var txs []model.InternalTransaction
	tableName := r.internalTxTable(chainID)

	err := r.db.Table(tableName).
		Where("parent_hash = ?", parentHash).
		Order("call_index asc"). // 【关键】按执行顺序升序排列
		Find(&txs).Error

	return txs, err
}

// UpdateAddressState 存在则更新，不存在则插入
// UpdateAddressState 增加 block 参数，支持区块高度持久化
func (r *Repository) UpdateAddressState(chainID int, addr string, balance string, txCount, transferCount, gasConsumed, block uint64, isContract bool) error {
	tableName := fmt.Sprintf("chain_%d.addresses", chainID)

	query := fmt.Sprintf(`
    INSERT INTO %s (chain_id, address, balance, tx_count, transfer_count, gas_consumed, last_updated_block, is_contract, is_verified, updated_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, false, NOW())
    ON CONFLICT (chain_id, address) 
    DO UPDATE SET 
        balance = EXCLUDED.balance, 
        tx_count = EXCLUDED.tx_count, 
        transfer_count = EXCLUDED.transfer_count, 
        gas_consumed = EXCLUDED.gas_consumed,
        last_updated_block = EXCLUDED.last_updated_block, -- 更新最后更新高度
        is_contract = EXCLUDED.is_contract,
        updated_at = NOW()`, tableName)

	// 这里对应的参数顺序必须和上面 VALUES 括号里的顺序完全一致：
	// 1.chainID, 2.addr, 3.balance, 4.txCount, 5.transferCount, 6.gasConsumed, 7.block, 8.isContract
	return r.db.Exec(query, chainID, addr, balance, txCount, transferCount, gasConsumed, block, isContract).Error
}

// UpdateTokenBalance 更新特定地址的代币余额
func (r *Repository) UpdateTokenBalance(chainID int, tokenAddr, ownerAddr, balance string) error {
	tableName := fmt.Sprintf("chain_%d.token_balances", chainID)

	// 使用 Upsert 逻辑
	query := fmt.Sprintf(`
		INSERT INTO %s (chain_id, token_address, owner_address, balance, updated_at)
		VALUES (?, ?, ?, ?, NOW())
		ON CONFLICT (chain_id, token_address, owner_address) 
		DO UPDATE SET balance = EXCLUDED.balance, updated_at = NOW()`, tableName)

	return r.db.Exec(query, chainID, tokenAddr, ownerAddr, balance).Error
}

// GetTopAccounts 按照余额降序排列
func (r *Repository) GetTopAccounts(chainID int, page, size int) ([]model.Address, int64, error) {
	var list []model.Address
	var total int64
	tableName := fmt.Sprintf("chain_%d.addresses", chainID)
	if err := r.db.Table(tableName).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := r.db.Table(tableName).
		Order("balance DESC"). // numeric 类型排序非常快
		Limit(size).
		Offset((page - 1) * size).
		Find(&list).Error

	return list, total, err
}

func (r *Repository) SaveVerifiedContract(c *model.Contract) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table(fmt.Sprintf("chain_%d.contracts", c.ChainID)).Create(c).Error; err != nil {
			return err
		}
		addrTable := fmt.Sprintf("chain_%d.addresses", c.ChainID)
		return tx.Table(addrTable).Where("address = ?", c.Address).Updates(map[string]interface{}{
			"is_verified": true,
			"is_contract": true,
		}).Error
	})
}

// SaveContractBaseInfo 存储合约部署的基础信息
func (r *Repository) SaveContractBaseInfo(chainID int, contract model.Contract) error {
	if contract.Address == "" {
		return nil
	}
	tableName := fmt.Sprintf("chain_%d.contracts", chainID)

	// 修改点 1：确保 VerifiedAt 在未验证时不发送无效日期（Postgres 不接受 0000-00-00）
	// 如果你的 VerifiedAt 是 time.Time 类型，建议在 struct 里改为 *time.Time 允许 NULL

	return r.db.Table(tableName).Clauses(clause.OnConflict{
		// 修改点 2：冲突列必须匹配主键 (chain_id, address)
		Columns:   []clause.Column{{Name: "chain_id"}, {Name: "address"}},
		DoNothing: true,
	}).Create(&contract).Error
}

// GetVerifiedContractList 明确指定扫描到你的模型切片中
func (r *Repository) GetVerifiedContractList(chainID int, page, size int, tokenType string) ([]model.Contract, int64, error) {
	var contracts []model.Contract
	var total int64
	cTable := fmt.Sprintf("chain_%d.contracts", chainID)
	if err := r.db.Table(cTable).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	query := r.db.Table(cTable)
	if tokenType != "" && tokenType != "all" {
		query = query.Where("token_type = ?", tokenType)
	}

	err := query.Order("verified_at desc").
		Limit(size).
		Offset((page - 1) * size).
		Find(&contracts).Error
	return contracts, total, err
}

func (r *Repository) GetContractStats(chainID int) (total int64, verified int64) {
	r.db.Table(fmt.Sprintf("chain_%d.addresses", chainID)).Where("is_contract = true").Count(&total)
	r.db.Table(fmt.Sprintf("chain_%d.contracts", chainID)).Count(&verified)
	return
}

func (r *Repository) GetDeposits(chainID int, page, size int) ([]model.Deposit, int64, error) {
	var list []model.Deposit
	var total int64
	tableName := fmt.Sprintf("chain_%d.deposits", chainID)
	if err := r.db.Table(tableName).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := r.db.Table(r.depositTable(chainID)).
		Order("block_height desc").
		Limit(size).Offset((page - 1) * size).
		Find(&list).Error
	return list, total, err
}

func (r *Repository) GetWithdrawals(chainID int, page, size int) ([]model.Withdrawal, int64, string, error) {
	var list []model.Withdrawal
	var total int64
	var totalAmount string
	tableName := r.withdrawalTable(chainID)

	// 1. 获取总记录数
	if err := r.db.Table(tableName).Count(&total).Error; err != nil {
		return nil, 0, "0", err
	}

	// 2. 获取总提款金额 (Gwei 累加)
	r.db.Table(tableName).Select("COALESCE(SUM(CAST(value AS NUMERIC)), 0)").Row().Scan(&totalAmount)

	// 3. 分页查询列表
	err := r.db.Table(tableName).
		Order("block_height desc, index desc").
		Limit(size).
		Offset((page - 1) * size).
		Find(&list).Error

	return list, total, totalAmount, err
}

// CheckTokenExists 检查某条链是否已存过该代币
func (r *Repository) CheckTokenExists(chainID int, address string) bool {
	var count int64
	tableName := fmt.Sprintf("chain_%d.tokens", chainID)
	// 如果表不存在，GORM 会返回错误，这里简单处理
	r.db.Table(tableName).Where("address = ?", strings.ToLower(address)).Count(&count)
	return count > 0
}

// SaveToken 存入新代币元数据
func (r *Repository) SaveToken(chainID int, token model.Token) error {
	tableName := fmt.Sprintf("chain_%d.tokens", chainID)
	return r.db.Table(tableName).Clauses(clause.OnConflict{DoNothing: true}).Create(&token).Error
}

// GetTokenList 获取代币元数据列表
func (r *Repository) GetTokenList(chainID int, page, size int, tokenType string) ([]model.Token, int64, error) {
	var tokens []model.Token
	tableName := fmt.Sprintf("chain_%d.tokens", chainID)
	var total int64
	if err := r.db.Table(tableName).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	query := r.db.Table(tableName)

	// --- 核心过滤逻辑 ---
	// 如果前端传了具体的类型（如 ERC721），则增加 WHERE 条件
	if tokenType != "" && tokenType != "all" {
		query = query.Where("type = ?", tokenType)
	}

	err := query.Order("updated_at desc").
		Limit(size).
		Offset((page - 1) * size).
		Find(&tokens).Error

	return tokens, total, err
}

// GetTokenHoldersCount 获取某个代币的持有人总数
func (r *Repository) GetTokenHoldersCount(chainID int, tokenAddr string) (int64, error) {
	var count int64
	tableName := fmt.Sprintf("chain_%d.token_balances", chainID)

	// 逻辑：统计余额不为 0 的唯一地址数
	err := r.db.Table(tableName).
		Where("token_address = ? AND balance != '0'", strings.ToLower(tokenAddr)).
		Count(&count).Error

	return count, err
}

// GetTokenTransfers 获取代币转账流水（带代币信息）
func (r *Repository) GetTokenTransfers(chainID int, page, pageSize int) ([]GlobalTokenTransferScanResult, int64, error) {
	var results []GlobalTokenTransferScanResult
	var total int64

	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)

	// 1. 构建查询逻辑
	query := r.db.Table(ttTable + " as tt").
		Select("tt.*, t.name as token_name, t.symbol, t.decimals, t.type as t_type").
		Joins(fmt.Sprintf("LEFT JOIN %s as t ON tt.contract_address = t.address", tTable))

	// 2. 统计总数
	query.Count(&total)

	// 3. 执行分页查询
	offset := (page - 1) * pageSize
	err := query.Order("tt.block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Scan(&results).Error // 使用结构体接收

	return results, total, err
}

func (r *Repository) GetTransactionByHash(chainID int, hash string) (*model.Transaction, error) {
	var tx model.Transaction
	tableName := r.txTable(chainID)

	// 详情页需要查询所有字段，包括巨大的 input_data
	err := r.db.Table(tableName).Where("hash = ?", strings.ToLower(hash)).First(&tx).Error
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

// 修改返回值类型为 []TxTokenTransferScanResult
func (r *Repository) GetTokenTransfersByHash(chainID int, hash string, tokenType string) ([]TxTokenTransferScanResult, error) {
	var results []TxTokenTransferScanResult
	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)

	query := r.db.Table(ttTable+" as tt").
		Select("tt.from_address, tt.to_address, tt.contract_address, tt.amount, tt.token_id, t.name as token_name, t.symbol, t.decimals, t.type as token_type").
		Joins(fmt.Sprintf("LEFT JOIN %s as t ON tt.contract_address = t.address", tTable)).
		Where("tt.hash = ?", strings.ToLower(hash))

	if tokenType != "" && strings.ToLower(tokenType) != "all" {
		query = query.Where("LOWER(t.type) = ?", strings.ToLower(tokenType))
	}

	err := query.Order("tt.id asc").Scan(&results).Error // 使用 Scan 到结构体
	return results, err
}

// GetInternalTxsByHash 获取某笔交易关联的所有内部交易
func (r *Repository) GetInternalTxsByHash(chainID int, hash string) ([]model.InternalTransaction, error) {
	var txs []model.InternalTransaction
	// 动态生成表名
	tableName := fmt.Sprintf("chain_%d.internal_transactions", chainID)

	err := r.db.Table(tableName).
		Where("parent_hash = ?", strings.ToLower(hash)).
		// 关键：按 CallIndex 升序排列，还原链上真实的调用顺序
		Order("call_index asc").
		Find(&txs).Error

	return txs, err
}

func (r *Repository) GetLogsByTxHash(chainID int, hash string) ([]model.Log, error) {
	var logs []model.Log
	tableName := fmt.Sprintf("chain_%d.logs", chainID)
	err := r.db.Table(tableName).
		Where("tx_hash = ?", strings.ToLower(hash)).
		Order("log_index asc").
		Find(&logs).Error
	return logs, err
}

func (r *Repository) SaveBalanceChanges(chainID int, data []model.TxBalanceChange) error {
	if len(data) == 0 {
		return nil
	}
	// 动态切换 schema
	table := fmt.Sprintf("chain_%d.tx_balance_changes", chainID)
	// 使用 Create 批量插入
	return r.db.Table(table).Create(&data).Error
}

// GetBalanceChangesByHash 根据交易哈希获取余额变动记录
func (r *Repository) GetBalanceChangesByHash(chainID int, hash string) ([]model.TxBalanceChange, error) {
	var results []model.TxBalanceChange

	// 1. 构造对应链的表名 (例如 chain_555555555.tx_balance_changes)
	table := fmt.Sprintf("chain_%d.tx_balance_changes", chainID)

	// 2. 执行查询
	// 使用 strings.ToLower 确保哈希匹配，Find 会返回多条记录
	err := r.db.Table(table).Where("tx_hash = ?", strings.ToLower(hash)).Find(&results).Error

	return results, err
}

func (r *Repository) GetAddressTransactions(chainID int, address string, direction string, page, pageSize int) ([]model.Transaction, int64, error) {
	var txs []model.Transaction
	var total int64
	table := fmt.Sprintf("chain_%d.transactions", chainID)
	addr := strings.ToLower(address)

	// 1. 初始化查询对象
	query := r.db.Table(table)

	// 2. 根据前端传来的方向进行过滤
	switch strings.ToLower(direction) {
	case "out": // 仅发送
		query = query.Where("from_address = ?", addr)
	case "in": // 仅接收
		query = query.Where("to_address = ?", addr)
	default: // 全部
		query = query.Where("from_address = ? OR to_address = ?", addr, addr)
	}

	// 3. 统计总数 (用于分页元数据)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 4. 执行分页，按区块高度倒序排列
	offset := (page - 1) * pageSize
	err := query.Order("block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Find(&txs).Error

	return txs, total, err
}

func (r *Repository) GetAddressTokenTransfers(chainID int, address string, tokenType string, page, pageSize int) ([]TokenTransferScanResult, int64, error) {
	var results []TokenTransferScanResult // 使用结构体
	var total int64

	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)
	addr := strings.ToLower(address)

	query := r.db.Table(ttTable+" as tt").
		Select("tt.*, t.name as token_name, t.symbol, t.decimals, t.type as t_type").
		Joins(fmt.Sprintf("LEFT JOIN %s as t ON tt.contract_address = t.address", tTable)).
		Where("(tt.from_address = ? OR tt.to_address = ?)", addr, addr)

	if tokenType != "" && strings.ToLower(tokenType) != "all" {
		query = query.Where("LOWER(t.type) = ?", strings.ToLower(tokenType))
	}

	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Order("tt.block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Scan(&results).Error // GORM 会自动根据结构体类型将 NUMERIC 转为 string

	return results, total, err
}

func (r *Repository) GetAddressTokenBalances(chainID int, address string, tokenType string, page, pageSize int) ([]TokenBalanceScanResult, int64, error) {
	var results []TokenBalanceScanResult
	var total int64
	
	tbTable := fmt.Sprintf("chain_%d.token_balances", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)
	addr := strings.ToLower(address)

	// 1. 构建基础查询
	query := r.db.Table(tbTable+" as tb").
		Select("tb.token_address, tb.balance as raw_balance, t.name, t.symbol, t.decimals, t.type as t_type").
		Joins(fmt.Sprintf("LEFT JOIN %s as t ON tb.token_address = t.address", tTable)).
		Where("tb.owner_address = ? AND tb.balance > '0'", addr)

	// --- 核心新增：筛选逻辑 ---
	if tokenType != "" && strings.ToLower(tokenType) != "all" {
		// 统一转为大写进行匹配 (ERC20 / ERC721)
		query = query.Where("UPPER(t.type) = ?", strings.ToUpper(tokenType))
	}

	// 2. 统计当前筛选条件下的总数
	query.Count(&total)

	// 3. 分页查询
	offset := (page - 1) * pageSize
	err := query.Limit(pageSize).Offset(offset).Scan(&results).Error

	return results, total, err
}

func (r *Repository) GetAddressInternalTransactions(chainID int, address string, direction string, page, pageSize int) ([]model.InternalTransaction, int64, error) {
	var itxs []model.InternalTransaction
	var total int64
	table := fmt.Sprintf("chain_%d.internal_transactions", chainID)
	addr := strings.ToLower(address)

	query := r.db.Table(table)

	// 1. 应用方向筛选
	switch strings.ToLower(direction) {
	case "out":
		query = query.Where("from_address = ?", addr)
	case "in":
		query = query.Where("to_address = ?", addr)
	default:
		query = query.Where("from_address = ? OR to_address = ?", addr, addr)
	}

	// 2. 统计总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 3. 执行分页查询
	offset := (page - 1) * pageSize
	err := query.Order("block_height DESC, id ASC"). // 建议加 id 排序保证同一块内的顺序
								Limit(pageSize).
								Offset(offset).
								Find(&itxs).Error

	return itxs, total, err
}

func (r *Repository) GetAddressBalanceHistory(chainID int, address string, page, pageSize int) ([]map[string]interface{}, int64, error) {
	var results []map[string]interface{}
	var total int64

	bcTable := fmt.Sprintf("chain_%d.tx_balance_changes", chainID)
	txTable := fmt.Sprintf("chain_%d.transactions", chainID)
	addr := strings.ToLower(address)

	// 1. 构建查询逻辑
	// 关联 tx_balance_changes 和 transactions 表
	query := r.db.Table(bcTable+" as bc").
		Select("bc.after_value, bc.change_value, bc.tx_hash, t.block_height, t.timestamp").
		Joins(fmt.Sprintf("INNER JOIN %s as t ON bc.tx_hash = t.hash", txTable)).
		Where("bc.address = ? AND bc.asset_type = 'native'", addr)

	// 2. 统计总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 3. 执行分页查询，按高度倒序
	offset := (page - 1) * pageSize
	err := query.Order("t.block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Scan(&results).Error

	return results, total, err
}

func (r *Repository) GetBlockDetail(chainID int, heightOrHash string) (*model.Block, int64, error) {
	var block model.Block
	table := fmt.Sprintf("chain_%d.blocks", chainID)
	wdTable := fmt.Sprintf("chain_%d.withdrawals", chainID)

	// 1. 根据高度或哈希查找区块
	query := r.db.Table(table)
	if len(heightOrHash) == 66 {
		query = query.Where("hash = ?", strings.ToLower(heightOrHash))
	} else {
		query = query.Where("height = ?", heightOrHash)
	}

	if err := query.First(&block).Error; err != nil {
		return nil, 0, err
	}

	// 2. 统计提款数量
	var wdCount int64
	r.db.Table(wdTable).Where("block_height = ?", block.Height).Count(&wdCount)

	return &block, wdCount, nil
}

func (r *Repository) GetBlockTransactions(chainID int, height uint64, page, pageSize int) ([]model.Transaction, int64, error) {
	var txs []model.Transaction
	var total int64
	table := fmt.Sprintf("chain_%d.transactions", chainID)

	// 1. 构建查询对象
	query := r.db.Table(table).Where("block_height = ?", height)

	// 2. 统计该区块总交易数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 3. 执行分页查询 (按 ID 或 TransactionIndex 升序，还原区块内打包顺序)
	offset := (page - 1) * pageSize
	err := query.Order("hash ASC").
		Limit(pageSize).
		Offset(offset).
		Find(&txs).Error

	return txs, total, err
}

func (r *Repository) GetBlockInternalTransactions(chainID int, height uint64, page, pageSize int) ([]model.InternalTransaction, int64, error) {
	var itxs []model.InternalTransaction
	var total int64
	table := fmt.Sprintf("chain_%d.internal_transactions", chainID)

	// 1. 构建查询对象
	query := r.db.Table(table).Where("block_height = ?", height)

	// 2. 统计总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 3. 分页查询 (按 ID 排序保证顺序)
	offset := (page - 1) * pageSize
	err := query.Order("id ASC").
		Limit(pageSize).
		Offset(offset).
		Find(&itxs).Error

	return itxs, total, err
}

func (r *Repository) GetBlockWithdrawals(chainID int, height uint64, page, pageSize int) ([]model.Withdrawal, int64, error) {
	var results []model.Withdrawal
	var total int64
	table := fmt.Sprintf("chain_%d.withdrawals", chainID)

	query := r.db.Table(table).Where("block_height = ?", height)

	// 1. 统计总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 2. 分页查询 (按 index 升序，还原块内顺序)
	offset := (page - 1) * pageSize
	err := query.Order("index ASC").
		Limit(pageSize).
		Offset(offset).
		Find(&results).Error

	return results, total, err
}

func (r *Repository) GetContractTransactions(chainID int, address string, page, pageSize int) ([]model.Transaction, int64, error) {
	var txs []model.Transaction
	var total int64
	table := fmt.Sprintf("chain_%d.transactions", chainID)
	addr := strings.ToLower(address)

	// 1. 构建查询条件：该合约作为发送者或接收者
	query := r.db.Table(table).Where("from_address = ? OR to_address = ?", addr, addr)

	// 2. 统计总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 3. 分页查询，按高度倒序
	offset := (page - 1) * pageSize
	err := query.Order("block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Find(&txs).Error

	return txs, total, err
}

// 修改返回值类型：从 []map[string]interface{} 改为 []TokenTransferScanResult
func (r *Repository) GetContractTokenTransfers(chainID int, address string, tokenType string, page, pageSize int) ([]TokenTransferScanResult, int64, error) {
	var results []TokenTransferScanResult // 1. 使用结构体数组
	var total int64

	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)
	addr := strings.ToLower(address)

	// 2. 构建查询 (SQL 逻辑不变)
	query := r.db.Table(ttTable+" as tt").
		Select("tt.*, t.name as token_name, t.symbol, t.decimals, t.type as t_type").
		Joins(fmt.Sprintf("LEFT JOIN %s as t ON tt.contract_address = t.address", tTable)).
		Where("tt.contract_address = ?", addr)

	if tokenType != "" && strings.ToLower(tokenType) != "all" {
		query = query.Where("LOWER(t.type) = ?", strings.ToLower(tokenType))
	}

	query.Count(&total)

	// 3. 执行分页并 Scan 到结构体中
	offset := (page - 1) * pageSize
	err := query.Order("tt.block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Scan(&results).Error // GORM 会自动根据结构体里的 string 标签处理数字，防止 e+19

	return results, total, err
}

// GetContractHeldTokens 升级版
func (r *Repository) GetContractHeldTokens(chainID int, contractAddr string, tokenType string, page, pageSize int) ([]TokenBalanceScanResult, int64, error) {
	var results []TokenBalanceScanResult // 使用结构体数组替代 map
	var total int64

	tbTable := fmt.Sprintf("chain_%d.token_balances", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)
	addr := strings.ToLower(contractAddr)

	// 1. 构建查询
	query := r.db.Table(tbTable+" as tb").
		Select("tb.balance as raw_balance, tb.token_address, t.name, t.symbol, t.decimals, t.type as t_type").
		Joins(fmt.Sprintf("LEFT JOIN %s as t ON tb.token_address = t.address", tTable)).
		Where("tb.owner_address = ? AND tb.balance > '0'", addr)

	if tokenType != "" && strings.ToLower(tokenType) != "all" {
		query = query.Where("LOWER(t.type) = ?", strings.ToLower(tokenType))
	}

	// 2. 统计总数
	query.Count(&total)

	// 3. 执行 Scan（GORM 会根据 TokenBalanceScanResult 的类型进行自动转换）
	offset := (page - 1) * pageSize
	err := query.Limit(pageSize).Offset(offset).Scan(&results).Error

	return results, total, err
}

func (r *Repository) GetAddressAllActivities(chainID int, address string, page, pageSize int) ([]UnifiedActivityScanResult, int64, error) {
	var results []UnifiedActivityScanResult
	var total int64
	addr := strings.ToLower(address)

	txTable := fmt.Sprintf("chain_%d.transactions", chainID)
	itTable := fmt.Sprintf("chain_%d.internal_transactions", chainID)
	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)

	// 1. 统计总数 (保持不变)
	countSQL := fmt.Sprintf(`
		SELECT (
			(SELECT count(*) FROM %s WHERE from_address = ? OR to_address = ?) +
			(SELECT count(*) FROM %s WHERE from_address = ? OR to_address = ?) +
			(SELECT count(*) FROM %s WHERE from_address = ? OR to_address = ?)
		) as total`, txTable, itTable, ttTable)
	r.db.Raw(countSQL, addr, addr, addr, addr, addr, addr).Scan(&total)

	// 2. 聚合查询 (字段名必须与结构体 tag 一致)
	querySQL := fmt.Sprintf(`
		(SELECT hash, block_height, timestamp, from_address, to_address, value, 'NATIVE' as symbol, 'native' as type, method as action, '' as token_id, status, 18 as decimals, '' as contract FROM %s WHERE from_address = ? OR to_address = ?)
		UNION ALL
		(SELECT parent_hash as hash, block_height, timestamp, from_address, to_address, value, 'NATIVE' as symbol, 'internal' as type, type as action, '' as token_id, status, 18 as decimals, '' as contract FROM %s WHERE from_address = ? OR to_address = ?)
		UNION ALL
		(SELECT tt.hash, tt.block_height, tt.timestamp, tt.from_address, tt.to_address, tt.amount as value, t.symbol, 'token' as type, 'Transfer' as action, tt.token_id, 1 as status, t.decimals, tt.contract_address as contract 
		 FROM %s tt LEFT JOIN %s t ON tt.contract_address = t.address WHERE tt.from_address = ? OR tt.to_address = ?)
		ORDER BY block_height DESC, timestamp DESC
		LIMIT ? OFFSET ?`, txTable, itTable, ttTable, tTable)

	offset := (page - 1) * pageSize
	// 这里的 Scan 会自动将数据库的原始数字填充到结构体的 string 字段中
	err := r.db.Raw(querySQL, addr, addr, addr, addr, addr, addr, pageSize, offset).Scan(&results).Error

	return results, total, err
}

func (r *Repository) GetContractInternalTxs(chainID int, address string, page, pageSize int) ([]InternalTxScanResult, int64, error) {
	var results []InternalTxScanResult
	var total int64
	table := fmt.Sprintf("chain_%d.internal_transactions", chainID)
	addr := strings.ToLower(address)

	// 1. 构建查询对象
	query := r.db.Table(table).Where("from_address = ? OR to_address = ?", addr, addr)

	// 2. 统计总数
	query.Count(&total)

	// 3. 执行分页查询 (按高度倒序，同一个块内按执行顺序升序)
	offset := (page - 1) * pageSize
	err := query.Order("block_height DESC, call_index ASC").
		Limit(pageSize).
		Offset(offset).
		Scan(&results).Error

	return results, total, err
}

func (r *Repository) GetContractBalanceHistory(chainID int, address string, page, pageSize int) ([]ContractBalanceHistoryScanResult, int64, error) {
	var results []ContractBalanceHistoryScanResult
	var total int64

	bcTable := fmt.Sprintf("chain_%d.tx_balance_changes", chainID)
	txTable := fmt.Sprintf("chain_%d.transactions", chainID)
	addr := strings.ToLower(address)

	// 1. 构建查询对象：关联变动表和交易表
	query := r.db.Table(bcTable+" as bc").
		Select("bc.tx_hash, bc.after_value, bc.change_value, t.block_height, t.timestamp").
		Joins(fmt.Sprintf("INNER JOIN %s as t ON bc.tx_hash = t.hash", txTable)).
		Where("bc.address = ? AND bc.asset_type = 'native'", addr)

	// 2. 统计总数
	query.Count(&total)

	// 3. 执行分页查询 (按区块高度倒序)
	offset := (page - 1) * pageSize
	err := query.Order("t.block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Scan(&results).Error

	return results, total, err
}

func (r *Repository) GetContractLogs(chainID int, address string, page, pageSize int) ([]model.Log, int64, error) {
	var logs []model.Log
	var total int64
	table := fmt.Sprintf("chain_%d.logs", chainID)
	addr := strings.ToLower(address)

	query := r.db.Table(table).Where("address = ?", addr)
	query.Count(&total)

	offset := (page - 1) * pageSize
	// 合约日志流通常按高度倒序排列（最新的在最上面）
	err := query.Order("block_height DESC").
		Limit(pageSize).
		Offset(offset).
		Find(&logs).Error

	return logs, total, err
}

func (r *Repository) GetTokenDetailStats(chainID int, address string) (map[string]interface{}, error) {
	addr := strings.ToLower(address)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)
	ttTable := fmt.Sprintf("chain_%d.token_transfers", chainID)
	tbTable := fmt.Sprintf("chain_%d.token_balances", chainID)

	var token model.Token
	// 1. 获取元数据
	if err := r.db.Table(tTable).Where("address = ?", addr).First(&token).Error; err != nil {
		return nil, err
	}

	// 2. 统计转账总数
	var transfersCount int64
	r.db.Table(ttTable).Where("contract_address = ?", addr).Count(&transfersCount)

	// 3. 统计持有人数 (余额 > 0 的去重地址)
	var holdersCount int64
	r.db.Table(tbTable).Where("token_address = ? AND balance > '0'", addr).Count(&holdersCount)

	return map[string]interface{}{
		"token":           token,
		"transfers_count": transfersCount,
		"holders_count":   holdersCount,
	}, nil
}

func (r *Repository) GetTokenHolders(chainID int, tokenAddr string, page, pageSize int) ([]TokenHolderScanResult, int64, error) {
	var results []TokenHolderScanResult
	var total int64

	tbTable := fmt.Sprintf("chain_%d.token_balances", chainID)
	tTable := fmt.Sprintf("chain_%d.tokens", chainID)
	tokenAddr = strings.ToLower(tokenAddr)

	// 1. 统计持有人总数 (balance > 0)
	r.db.Table(tbTable).Where("token_address = ? AND balance > '0'", tokenAddr).Count(&total)

	// 2. 关联查询：查询持有人余额 + 代币总供应量
	offset := (page - 1) * pageSize
	err := r.db.Table(tbTable+" as tb").
		Select("tb.owner_address, tb.balance, t.total_supply, t.decimals").
		Joins(fmt.Sprintf("INNER JOIN %s as t ON tb.token_address = t.address", tTable)).
		Where("tb.token_address = ? AND tb.balance > '0'", tokenAddr).
		Order("CAST(tb.balance AS NUMERIC) DESC"). // 强制转为数字排序，确保巨鲸排在最前
		Limit(pageSize).
		Offset(offset).
		Scan(&results).Error

	return results, total, err
}

func (r *Repository) GetGlobalChainStats(chainID int) (*model.GlobalChainStats, error) {
	// 直接使用定义的结构体，结构体的字段是可以取地址的
	var stats model.GlobalChainStats
	schemaName := fmt.Sprintf("chain_%d", chainID)

	// 1. 获取总区块数
	r.db.Table(schemaName + ".blocks").Select("COALESCE(MAX(height), 0)").Scan(&stats.TotalBlocks)

	// 2. 获取总交易数
	r.db.Table(schemaName + ".blocks").Select("COALESCE(SUM(tx_count), 0)").Scan(&stats.TotalTxns)

	// 3. 获取总钱包地址数 (is_contract = false)
	r.db.Table(schemaName+".addresses").
		Where("is_contract = ?", false).
		Count(&stats.TotalAddresses)

	// 4. 获取总合约数 (is_contract = true)
	r.db.Table(schemaName+".addresses").
		Where("is_contract = ?", true).
		Count(&stats.TotalContracts)

	return &stats, nil
}

func (r *Repository) GetHomePageDetailedStats(chainID int) (map[string]interface{}, error) {
	res := make(map[string]interface{})
	schemaName := fmt.Sprintf("chain_%d", chainID)

	// 1. 获取当前 24h 数据 (TxVolume, BlockCount)
	var current24h struct {
		TxSum    int64
		BlockCnt int64
	}
	r.db.Table(schemaName + ".blocks").
		Select("SUM(tx_count) as tx_sum, COUNT(*) as block_cnt").
		Where("timestamp >= NOW() - INTERVAL '24 hours'").
		Scan(&current24h)

	// 2. 获取上一个 24h 数据 (用于计算增长率)
	var prev24h struct {
		TxSum    int64
		BlockCnt int64
	}
	r.db.Table(schemaName + ".blocks").
		Select("SUM(tx_count) as tx_sum, COUNT(*) as block_cnt").
		Where("timestamp >= NOW() - INTERVAL '48 hours' AND timestamp < NOW() - INTERVAL '24 hours'").
		Scan(&prev24h)

	// 3. 计算最近 100 个块的平均出块时间
	var avgTime float64
	r.db.Raw(fmt.Sprintf(`
		SELECT (EXTRACT(EPOCH FROM MAX(timestamp)) - EXTRACT(EPOCH FROM MIN(timestamp))) / 99
		FROM (SELECT timestamp FROM %s.blocks ORDER BY height DESC LIMIT 100) as last100
	`, schemaName)).Scan(&avgTime)

	// 4. 获取最新块的 BaseFee
	var latestBlock model.Block
	r.db.Table(schemaName + ".blocks").Order("height DESC").First(&latestBlock)

	res["current24h"] = current24h
	res["prev24h"] = prev24h
	res["avgTime"] = avgTime
	res["latestBlock"] = latestBlock

	return res, nil
}

// UpdateContractVerification 更新合约验证成功后的详细信息
func (r *Repository) UpdateContractVerification(chainID int, address string, data map[string]interface{}) error {
	// 1. 动态构造对应链的表名，例如 chain_1008611.contracts
	tableName := fmt.Sprintf("chain_%d.contracts", chainID)

	// 2. 使用 Updates 方法批量更新字段
	// 注意：address 必须强制转为小写以匹配数据库索引
	return r.db.Table(tableName).
		Where("address = ?", strings.ToLower(address)).
		Updates(data).Error
}

func (r *Repository) GetVerifiedContractsRaw(chainID int, tokenType string, searchAddr string, page, pageSize int) ([]model.VerifiedContractItem, int64, error) {
	schemaName := fmt.Sprintf("chain_%d", chainID)
	cTable := schemaName + ".contracts"
	aTable := schemaName + ".addresses"
	tTable := schemaName + ".tokens" // 引入代币表

	var items []model.VerifiedContractItem
	var total int64

	// 1. 修改 Select：使用 COALESCE 优先取 tokens 表的类型，如果合约表没有则补位
	query := r.db.Table(cTable + " as c").
		Select("c.*, a.balance, a.updated_at as last_act_time, COALESCE(t.type, c.token_type) as token_type").
		Joins(fmt.Sprintf("LEFT JOIN %s as a ON c.address = a.address", aTable)).
		Joins(fmt.Sprintf("LEFT JOIN %s as t ON c.address = t.address", tTable)). // 关联 tokens 表
		Where("c.verified_at IS NOT NULL")

	// 2. 增强筛选逻辑：支持多种拼写习惯
	if tokenType != "" && strings.ToLower(tokenType) != "all" {
		t := strings.ToLower(tokenType)
		// 兼容 ERC-721 和 ERC721 这种写法
		if t == "erc721" || t == "erc-721" {
			query = query.Where("LOWER(t.type) IN ? OR LOWER(c.token_type) IN ?", []string{"erc721", "erc-721"}, []string{"erc721", "erc-721"})
		} else if t == "erc20" || t == "erc-20" {
			query = query.Where("LOWER(t.type) IN ? OR LOWER(c.token_type) IN ?", []string{"erc20", "erc-20"}, []string{"erc20", "erc-20"})
		} else {
			query = query.Where("LOWER(t.type) = ? OR LOWER(c.token_type) = ?", t, t)
		}
	}

	if searchAddr != "" {
		query = query.Where("c.address = ?", strings.ToLower(searchAddr))
	}

	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Order("c.verified_at DESC").
		Limit(pageSize).Offset(offset).
		Scan(&items).Error

	return items, total, err
}

// GetInternalCreationCode 寻找内部交易中产生的创建代码
func (r *Repository) GetInternalCreationCode(chainID int, txHash string, contractAddr string) (string, error) {
	var itx model.InternalTransaction
	table := fmt.Sprintf("chain_%d.internal_transactions", chainID)

	// 在该笔交易的内部交易中，寻找创建该合约地址的那一条记录
	// 注意：CREATE/CREATE2 操作的 ToAddress 就是新合约地址
	err := r.db.Table(table).
		Where("hash = ? AND (type = 'CREATE' OR type = 'CREATE2') AND to_address = ?",
			strings.ToLower(txHash), strings.ToLower(contractAddr)).
		First(&itx).Error

	return itx.Value, err // 假设你的 ITX 表里 Value 字段存了 init code，或者你需要一个单独的字段
}

// GetContractByAddress 获取单个合约的完整记录
func (r *Repository) GetContractByAddress(chainID int, address string) (*model.Contract, error) {
	var contract model.Contract
	tableName := fmt.Sprintf("chain_%d.contracts", chainID)
	
	err := r.db.Table(tableName).Where("address = ?", strings.ToLower(address)).First(&contract).Error
	return &contract, err
}

// CreateBlockAnchor 插入一个虚拟锚点，用于指定扫描起始高度
func (r *Repository) CreateBlockAnchor(chainID int, startHeight uint64) error {
	if startHeight == 0 {
		return nil // 如果是0，让扫描器自然从0开始，无需锚点
	}

	tableName := fmt.Sprintf("chain_%d.blocks", chainID)
	// 预埋高度为 startHeight - 1 的块
	anchorHeight := startHeight - 1
	
	// 构造一个极简的虚拟块记录
	anchor := map[string]interface{}{
		"chain_id":    chainID,
		"height":      anchorHeight,
		"hash":        fmt.Sprintf("0xanchor-%d-%d", chainID, anchorHeight), // 确保唯一
		"parent_hash": "0x0000000000000000000000000000000000000000000000000000000000000000",
		"miner":       "0x0000000000000000000000000000000000000000",
		"timestamp":   time.Now(),
		"created_at":  time.Now(),
	}

	return r.db.Table(tableName).Create(&anchor).Error
}

