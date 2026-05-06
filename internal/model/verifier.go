package model

import "time"

// UserVerifyRequest 前端发给 Go 后端的请求
type UserVerifyRequest struct {
	Address          string            `json:"address" binding:"required"`
	CompilerVersion  string            `json:"compiler_version" binding:"required"`
	SourceFiles      map[string]string `json:"source_files" binding:"required"` // 文件名: 源码
	OptimizationRuns int               `json:"optimization_runs"`               // 默认 200
	EvmVersion       string            `json:"evm_version"`                     // 默认 default
	LicenseType      string            `json:"license_type"`
}

// RustVerifierRequest Go 发给 Rust 验证器的请求 (对标 V2 API)
type RustVerifierRequest struct {
	Bytecode         string            `json:"bytecode"`
	BytecodeType     string            `json:"bytecodeType"` // "DEPLOYED_BYTECODE"
	CompilerVersion  string            `json:"compilerVersion"`
	SourceFiles      map[string]string `json:"sourceFiles"`
	EvmVersion       string            `json:"evmVersion"`
	OptimizationRuns int               `json:"optimizationRuns"`
}

// RustVerifierResponse 接收 Rust 验证器的响应
type RustVerifierResponse struct {
	Status  string `json:"status"`  // SUCCESS, FAILURE
	Message string `json:"message"` // 报错信息
	Address string `json:"address"` // 必须有这一行
	Source  *struct {
		ContractName         string            `json:"contractName"`
		Abi                  string            `json:"abi"`
		ConstructorArguments string            `json:"constructorArguments"`
		CompilerSettings     string            `json:"compilerSettings"`
		SourceFiles          map[string]string `json:"sourceFiles"`
	} `json:"source"`
}

type UniversalVerifyRequest struct {
	Address          string            `json:"address" binding:"required"`
	VerifyType       string            `json:"verify_type" binding:"required"` // 对应 methods 中的 value
	CompilerVersion  string            `json:"compiler_version" binding:"required"`
	
	// Multi-part 使用的字段
	SourceFiles      map[string]string `json:"source_files"` 
	SourceCode        string            `json:"source_code"`		
	// Standard-JSON 使用的字段
	StandardJsonInput string           `json:"standard_json_input"` 
	
	// 通用设置
	OptimizationRuns int               `json:"optimization_runs"`
	EvmVersion       string            `json:"evm_version"`
	LicenseType      string            `json:"license_type"`
}

// VerifiedContractItem 数据库扫描结构
type VerifiedContractItem struct {
	Address         string    `gorm:"column:address"`
	Name            string    `gorm:"column:name"`
	Balance         string    `gorm:"column:balance"`
	CompilerVersion string    `gorm:"column:compiler_version"`
	Language        string    `gorm:"column:language"`
	Optimization    bool      `gorm:"column:optimization"`
	ConstructorArgs string    `gorm:"column:constructor_args"` // 原始字符串
	License         string    `gorm:"column:license_type"`
	TokenType       string    `gorm:"column:token_type"`
	
	// 重点：使用 time.Time 接收，解决 Scan error
	VerifiedAt      time.Time `gorm:"column:verified_at"`
	LastActTime     time.Time `gorm:"column:last_act_time"` 
}

// VerifiedContractResponse 最终返回给前端的结构
type VerifiedContractResponse struct {
	Address         AddressIdentity `json:"address"`
	Name            string `json:"name"`
	Balance         string `json:"balance"`
	LastTxTime      int64  `json:"last_tx_time"` // Unix 时间戳
	CompilerVersion string `json:"compiler_version"`
	Language        string `json:"language"`
	Optimization    bool   `json:"optimization"`
	ConstructorArgs bool   `json:"constructor_args"` // 是否有构造参数
	VerifiedTime    int64  `json:"verified_time"`    // Unix 时间戳
	License         string `json:"license"`
	TokenType       string `json:"token_type"`
}

// VerifiedContractsPageResponse 页面外层结构
type VerifiedContractsPageResponse struct {
	TotalContracts  int64                      `json:"total_contracts"`
	NewContracts24h int64                      `json:"new_contracts_24h"`
	VerifiedCount   int64                      `json:"verified_count"`
	List            []VerifiedContractResponse `json:"list"`
}