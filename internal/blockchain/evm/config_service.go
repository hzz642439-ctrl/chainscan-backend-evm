package evm

import (
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/internal/model"
	"context"
	"fmt"
	"log"
)

// 定义一个链管理器的接口，避免直接引用 scanner 包
type IChainManager interface {
	AddAndStartNewChain(ctx context.Context, cfg model.ChainConfig) error
	StopChain(chainID int) error // 新增
    AddAndStart(ctx context.Context, cfg model.ChainConfig) error // 确保这个也暴露
}


func (s *Service) AdminAddChain(req model.AddChainRequest, scanMgr IChainManager) error {
	// 1. 构造配置模型
	newCfg := model.ChainConfig{
		ID:                req.ID,
		Name:              req.Name,
		RPC:               req.RPC,
		Symbol:            req.Symbol,
		ChainSeries:       req.ChainSeries,
		Decimals:          req.Decimals,
		
		// --- 确保这里赋值了 ---
		StartBlockNumber:  req.StartBlockNumber, 
		
		IsActive:          true,
		StaticBlockReward: "0",
	}

	// 2. 调用管理器（它会先存入 mainDB，然后启动协程）
	return scanMgr.AddAndStartNewChain(context.Background(), newCfg)
}

// UpdateChainConfig 修改并热重启链
func (s *Service) AdminUpdateChain(chainID int, req model.AddChainRequest, scanMgr IChainManager) error {
	// 1. 查找旧配置
	var cfg model.ChainConfig
	if err := database.Mgr.MainDB.First(&cfg, chainID).Error; err != nil {
		return fmt.Errorf("未找到该链配置")
	}

	// 2. 更新数据库字段
	cfg.Name = req.Name
	cfg.RPC = req.RPC
	cfg.Symbol = req.Symbol
	cfg.StartBlockNumber = req.StartBlockNumber
	// ... 其他字段 ...

	if err := database.Mgr.MainDB.Save(&cfg).Error; err != nil {
		return err
	}

	// 3. 热处理：如果链正在运行，先停掉再根据新配置重启
	_ = scanMgr.StopChain(chainID) // 忽略未运行的错误

	if cfg.IsActive {
		return scanMgr.AddAndStart(context.Background(), cfg)
	}
	return nil
}

// DeleteChain 逻辑删除（停用）
func (s *Service) AdminDeleteChain(chainID int, scanMgr IChainManager) error {
	// 1. 数据库逻辑删除 (设为不激活)
	err := database.Mgr.MainDB.Model(&model.ChainConfig{}).
		Where("id = ?", chainID).
		Update("is_active", false).Error
	if err != nil { return err }

	// 2. 核心：停止后台扫描进程
	return scanMgr.StopChain(chainID)
}

// AdminActivateChain 重新激活并启动已停用的链
func (s *Service) AdminActivateChain(chainID int, scanMgr IChainManager) error {
	// 1. 从主库读取该链的配置
	var cfg model.ChainConfig
	if err := database.Mgr.MainDB.First(&cfg, chainID).Error; err != nil {
		return fmt.Errorf("未找到 ID 为 %d 的链配置", chainID)
	}

	// 2. 检查是否已经是激活状态
	// 虽然 AddAndStart 内部有防重逻辑，但在 Service 层判断一下更友好
	if cfg.IsActive {
		// 如果数据库里是 true，但扫描器没跑（比如异常退出了），这里依然允许执行下一步
		log.Printf("[Admin] 链 %d 数据库状态已是激活，尝试强制拉起协程...", chainID)
	}

	// 3. 更新数据库状态为 true
	err := database.Mgr.MainDB.Model(&model.ChainConfig{}).
		Where("id = ?", chainID).
		Update("is_active", true).Error
	if err != nil {
		return fmt.Errorf("更新数据库状态失败: %v", err)
	}

	// 4. 调用管理器重新启动扫描协程
	// AddAndStart 内部会自动执行 initSchema (确保表都在) 并 go worker.Start()
	cfg.IsActive = true // 确保传给管理器的对象状态是正确的
	return scanMgr.AddAndStart(context.Background(), cfg)
}