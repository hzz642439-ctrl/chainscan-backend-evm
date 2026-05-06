package scanner

import (
	"context"
	"fmt"
	"log"
	"sync"

	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/common/database" // 引入多库管理包
	"chainscan-backend-evm/internal/model"

	"gorm.io/gorm"
)

type ScannerManager struct {
	mainDB  *gorm.DB                   // 始终指向 chainscan_main，用于读取配置
	workers map[int]context.CancelFunc // 记录运行中的协程
	mu      sync.Mutex
}

// NewScannerManager 现在只需要传入 MainDB 即可
func NewScannerManager(mainDB *gorm.DB) *ScannerManager {
	return &ScannerManager{
		mainDB:  mainDB,
		workers: make(map[int]context.CancelFunc),
	}
}

// StartAll 从主配置库读取所有链并启动
func (m *ScannerManager) StartAll(ctx context.Context) {
	var configs []model.ChainConfig
	// 从 chainscan_main 库读取配置
	m.mainDB.Find(&configs)

	for _, cfg := range configs {
		if cfg.IsActive {
			if err := m.AddAndStart(ctx, cfg); err != nil {
				log.Printf("[Manager] 启动链 %d 失败: %v", cfg.ID, err)
			}
		}
	}
}

// AddAndStart 核心重构：动态路由到不同的物理库
func (m *ScannerManager) AddAndStart(ctx context.Context, cfg model.ChainConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 1. 检查是否已经在运行
	if _, running := m.workers[cfg.ID]; running {
		return fmt.Errorf("chain %d is already running", cfg.ID)
	}

	// 2. 【核心修改】根据系列名获取对应的物理数据库连接 (如 chainscan_evm)
	// 这里调用你之前在 database 包里定义的 Mgr.GetDBBySeries
	seriesDB, err := database.Mgr.GetDB(cfg.ChainSeries)
	repo := blockchain.NewRepository(seriesDB)

	if err != nil {
		return fmt.Errorf("获取系列 %s 的数据库失败: %v", cfg.ChainSeries, err)
	}
	if seriesDB == nil {
		return fmt.Errorf("系列 %s 的数据库未连接，请检查 InitMultiDB 配置", cfg.ChainSeries)
	}

	// 3. 在对应的物理库中初始化该链的 Schema 和表
	if err := m.initSchema(seriesDB, cfg); err != nil {
		return err
	}


	// 5. 创建上下文
	workerCtx, cancel := context.WithCancel(ctx)
	m.workers[cfg.ID] = cancel

	// 6. 根据系列启动不同的 Worker
	switch cfg.ChainSeries {
	case "EVM":
		worker := NewEVMWorker(cfg, repo)
		go worker.Start(workerCtx)

		go StartTraceProcessor(workerCtx, repo, cfg.ID, cfg.RPC)

		go StartBalanceWorker(workerCtx, cfg.ID, cfg.RPC)

		go StartTokenBalanceWorker(workerCtx, cfg.ID, cfg.RPC)

		go StartBalanceStateProcessor(workerCtx, repo, cfg.ID, cfg.RPC, cfg.Symbol)

	case "TRON":
		// TODO: 后面在这里接入 NewTronWorker
		log.Printf("[Manager] 暂未实现 TRON 同步逻辑")
	default:
		log.Printf("[Manager] 不支持的链系列: %s", cfg.ChainSeries)
		cancel() // 如果不支持，取消上下文
		delete(m.workers, cfg.ID)
		return fmt.Errorf("unsupported series: %s", cfg.ChainSeries)
	}

	log.Printf("[Manager] 成功启动链扫描: %s (系列: %s, ID: %d)", cfg.Name, cfg.ChainSeries, cfg.ID)
	return nil
}

func (m *ScannerManager) initSchema(db *gorm.DB, cfg model.ChainConfig) error {
    schemaName := fmt.Sprintf("chain_%d", cfg.ID)
    db.Exec(fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schemaName))

    return db.Transaction(func(tx *gorm.DB) error {
        tx.Exec(fmt.Sprintf("SET LOCAL search_path TO %s", schemaName))

        // 根据不同的系列，迁移不同的模型数组
        switch cfg.ChainSeries {
		case "EVM":
			return tx.AutoMigrate(
			&model.Block{},
			&model.Transaction{},
			&model.InternalTransaction{},
			&model.Address{},
			&model.Contract{},
			&model.Deposit{},
			&model.Withdrawal{},
			&model.Token{},
			&model.TokenBalance{},
			&model.TokenTransfer{},
			&model.Log{},
			&model.TxBalanceChange{},
		)
		case "TVM":
            log.Printf("[Manager] 跳过非 EVM 系列的表结构迁移，ID: %d", cfg.ID)
            return nil
		
		case "SVM":
			log.Printf("[Manager] 跳过非 EVM 系列的表结构迁移，ID: %d", cfg.ID)
            return nil
		case "Cosmos":
			log.Printf("[Manager] 跳过非 EVM 系列的表结构迁移，ID: %d", cfg.ID)
            return nil
        default:
            return fmt.Errorf("unknown series")
        }
    })
}

func (m *ScannerManager) AddAndStartNewChain(ctx context.Context, cfg model.ChainConfig) error {
	// 1. 写入主配置库 (chainscan_main)
	if err := m.mainDB.Create(&cfg).Error; err != nil {
		return fmt.Errorf("failed to save config to DB: %v", err)
	}

	// 2. 调用已有的 AddAndStart 逻辑
	// 这个方法内部包含了：创建 Schema、同步表结构、启动各种 Worker 协程
	return m.AddAndStart(ctx, cfg)
}

// StopChain 停止一条链的扫描任务
func (m *ScannerManager) StopChain(chainID int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 1. 检查该链是否在运行
	cancel, running := m.workers[chainID]
	if !running {
		return fmt.Errorf("链 %d 当前并未在运行", chainID)
	}

	// 2. 发送信号停止 Goroutine
	cancel()

	// 3. 从内存 Map 中移除
	delete(m.workers, chainID)
	
	log.Printf("[Manager] 成功停止链扫描任务: ID %d", chainID)
	return nil
}