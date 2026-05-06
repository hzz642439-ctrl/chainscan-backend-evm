package evm

import (
	"bytes"
	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/common/redis"
	"chainscan-backend-evm/internal/model"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

type VerifierService struct {
	service *Service // 引用基础 Service 以复用 getChainContext
}

type VerificationOptionsResponse struct {
	Methods     []OptionItem `json:"methods"`
	Licenses    []OptionItem `json:"licenses"`
	Versions    []string     `json:"versions"`
	EvmVersions []OptionItem `json:"evm_versions"` // 新增这一行
}

type OptionItem struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type UniversalVerifyRequest struct {
	Address         string `json:"address" binding:"required"`
	VerifyType      string `json:"verify_type" binding:"required"`
	CompilerVersion string `json:"compiler_version" binding:"required"`

	// 增加这个标签，接收前端传来的文本
	SourceCode string `json:"source_code"`

	// 保持这个，用于接收多文件 Map
	SourceFiles map[string]string `json:"source_files"`

	StandardJsonInput string `json:"standard_json_input"`
	OptimizationRuns  int    `json:"optimization_runs"`
	EvmVersion        string `json:"evm_version"`
	LicenseType       string `json:"license_type"`
}

type DecodedInput struct {
	Method string       `json:"method"` // 函数名
	Params []ParamValue `json:"params"` // 参数列表
}

type ParamValue struct {
	Name  string      `json:"name"`  // 参数名
	Type  string      `json:"type"`  // 参数类型
	Value interface{} `json:"value"` // 真实数值
}

func (s *Service) GetVerificationOptions() (*VerificationOptionsResponse, error) {
	// 1. 获取动态的编译器版本列表 (复用之前的逻辑)
	versions, err := s.GetSolidityVersions()
	if err != nil {
		// 如果获取失败，为了保证页面能打开，给个空数组或记录日志
		versions = []string{}
	}

	// 2. 定义验证方式 (仅保留你打算先做的 Solidity 相关)
	methods := []OptionItem{
		{Value: "flattened-code", Label: "Solidity (Single file)"},
		{Value: "multi-part", Label: "Solidity (Multi-part files)"},
		{Value: "standard-input", Label: "Solidity (Standard JSON input)"},
		{Value: "solidity-hardhat", Label: "Solidity (Hardhat)"},
		{Value: "solidity-foundry", Label: "Solidity (Foundry)"},
	}

	// 3. 定义开源协议
	licenses := []OptionItem{
		{Value: "none", Label: "No License (None)"},
		{Value: "unlicense", Label: "The Unlicense (Unlicense)"},
		{Value: "mit", Label: "MIT License (MIT)"},
		{Value: "apache_2_0", Label: "Apache 2.0 (Apache)"},
		{Value: "gnu_gpl_v2", Label: "GNU General Public License v2.0 (GNU GPLv2)"},
		{Value: "gnu_gpl_v3", Label: "GNU General Public License v3.0 (GNU GPLv3)"},
		{Value: "gnu_lgpl_v2_1", Label: "GNU Lesser General Public License v2.1 (GNU LGPLv2.1)"},
		{Value: "gnu_lgpl_v3", Label: "GNU Lesser General Public License v3.0 (GNU LGPLv3)"},
		{Value: "bsd_2_clause", Label: "BSD 2-clause \"Simplified\" license (BSD-2-Clause)"},
		{Value: "bsd_3_clause", Label: "BSD 3-clause \"New\" Or \"Revised\" license (BSD-3-Clause)"},
		{Value: "mpl_2_0", Label: "Mozilla Public License 2.0 (MPL-2.0)"},
		{Value: "osl_3_0", Label: "Open Software License 3.0 (OSL-3.0)"},
	}

	// 4. 新增：EVM 版本列表 (按照以太坊演进顺序排列)
	evmVersions := []OptionItem{
		{Value: "default", Label: "default"},
		{Value: "homestead", Label: "homestead"},
		{Value: "tangerineWhistle", Label: "tangerineWhistle"},
		{Value: "spuriousDragon", Label: "spuriousDragon"},
		{Value: "byzantium", Label: "byzantium"},
		{Value: "constantinople", Label: "constantinople"},
		{Value: "petersburg", Label: "petersburg"},
		{Value: "istanbul", Label: "istanbul"},
		{Value: "berlin", Label: "berlin"},
		{Value: "london", Label: "london"},
		{Value: "paris", Label: "paris"},
		{Value: "shanghai", Label: "shanghai"},
		{Value: "cancun", Label: "cancun"},
		{Value: "prague", Label: "prague"},
		{Value: "osaka", Label: "osaka"},
	}

	return &VerificationOptionsResponse{
		Methods:     methods,
		Licenses:    licenses,
		Versions:    versions,
		EvmVersions: evmVersions,
	}, nil
}

func NewVerifierService(baseSvc *Service) *VerifierService {
	return &VerifierService{service: baseSvc}
}

// GetSolidityVersions 获取版本列表
func (s *Service) GetSolidityVersions() ([]string, error) {
	url := s.verifierURL + "/api/v2/verifier/solidity/versions"
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		CompilerVersions []string `json:"compilerVersions"`
	}
	json.NewDecoder(resp.Body).Decode(&result)
	return result.CompilerVersions, nil
}

// VerifySolidityMultiPart 核心验证逻辑
func (s *Service) VerifySolidityMultiPart(chainID int, req model.UniversalVerifyRequest) (*model.RustVerifierResponse, error) {
	// 1. 获取链配置
	_, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}

	// 2. 手动创建 RPC 客户端
	realClient, err := ethclient.Dial(cfg.RPC)
	if err != nil {
		return nil, fmt.Errorf("无法连接到该链的 RPC 节点: %v", err)
	}
	defer realClient.Close()

	// 3. 获取链上 Bytecode
	onchainCode, err := realClient.CodeAt(context.Background(), common.HexToAddress(req.Address), nil)
	if err != nil || len(onchainCode) <= 2 {
		return nil, fmt.Errorf("该地址在链上没有代码，无法验证")
	}

	// 4. 构造 Rust 验证器请求
	rustReq := model.RustVerifierRequest{
		Bytecode:         "0x" + common.Bytes2Hex(onchainCode),
		BytecodeType:     "DEPLOYED_BYTECODE",
		CompilerVersion:  req.CompilerVersion,
		SourceFiles:      req.SourceFiles,
		EvmVersion:       req.EvmVersion,
		OptimizationRuns: req.OptimizationRuns,
	}

	// 5. 发起 POST 请求
	url := s.verifierURL + "/api/v2/verifier/solidity/sources:verify-multi-part"
	jsonData, _ := json.Marshal(rustReq)

	httpResp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	var rustRes model.RustVerifierResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&rustRes); err != nil {
		return nil, fmt.Errorf("解析验证器返回失败: %v", err)
	}

	// 6. 如果验证成功，更新数据库
	if rustRes.Status == "SUCCESS" && rustRes.Source != nil {
		err = s.saveVerificationResult(chainID, req.Address, &rustRes, req)
		if err != nil {
			// 即使存库失败，我们也返回 SUCCESS 结果，但附带错误信息
			return &rustRes, fmt.Errorf("验证成功但存库失败: %v", err)
		}
		cacheKey := fmt.Sprintf("chainscan:abi:%d:%s", chainID, strings.ToLower(req.Address))
		redis.RDB.Set(context.Background(), cacheKey, rustRes.Source.Abi, 24*time.Hour)
	}

	return &rustRes, nil
}

// marshalSourceFiles 将 [文件名:源码内容] 的 Map 序列化为 JSON 字符串存储
func (s *Service) marshalSourceFiles(files map[string]string) string {
	if len(files) == 0 {
		return ""
	}
	// 将 map 转为 JSON 字节数组
	jsonData, err := json.Marshal(files)
	if err != nil {
		// 如果序列化失败，记录日志并返回空字符串，或者根据业务返回原始第一个文件的内容
		return ""
	}
	return string(jsonData)
}

func (s *Service) saveVerificationResult(chainID int, address string, res *model.RustVerifierResponse, req model.UniversalVerifyRequest) error {
	// 1. 处理源码存储逻辑
	var finalSourceCode string

	// 根据验证类型决定存什么到 source_code 字段
	if req.VerifyType == "standard-input" || req.VerifyType == "solidity-hardhat" || req.VerifyType == "solidity-foundry" {
		// 如果是 Standard JSON，直接存入原始 JSON 字符串
		finalSourceCode = req.StandardJsonInput
	} else {
		// 如果是 Multi-part 或 Single file，将 Map 序列化为 JSON 存储
		// 注意：这里优先存 Rust 返回的经过格式化的源码，如果没有，存用户传的
		if res.Source != nil && len(res.Source.SourceFiles) > 0 {
			finalSourceCode = s.marshalSourceFiles(res.Source.SourceFiles)
		} else {
			finalSourceCode = s.marshalSourceFiles(req.SourceFiles)
		}
	}

	// 2. 准备数据库更新数据
	updateData := map[string]interface{}{
		"name":              res.Source.ContractName,
		"abi":               res.Source.Abi,
		"source_code":       finalSourceCode,
		"compiler_version":  req.CompilerVersion,
		"optimization":      req.OptimizationRuns > 0,
		"optimization_runs": req.OptimizationRuns,
		"constructor_args":  res.Source.ConstructorArguments,
		"evm_version":       req.EvmVersion,
		"license_type":      req.LicenseType,
		"verified_at":       time.Now(),
	}
	cacheKey := fmt.Sprintf("chainscan:identity:%d:%s", chainID, strings.ToLower(address))
	redis.RDB.Del(context.Background(), cacheKey)

	// 3. 调用 Repository 执行更新
	return s.repo.UpdateContractVerification(chainID, address, updateData)

}

func (s *Service) UniversalVerify(chainID int, req model.UniversalVerifyRequest) (*model.RustVerifierResponse, error) {
	// 1. 基础校验与 Bytecode 获取 (复用你之前的代码)

	_, cfg, err := s.getChainContext(chainID)
	if err != nil {
		return nil, err
	}
	realClient, _ := ethclient.Dial(cfg.RPC)
	defer realClient.Close()
	onchainCode, err := realClient.CodeAt(context.Background(), common.HexToAddress(req.Address), nil)
	if err != nil {
		return nil, fmt.Errorf("查询链上代码失败: %v", err)
	}

	// 核心修正：字节码如果为空 (0x)，说明这只是一个普通钱包或空地址，不是合约
	if len(onchainCode) == 0 {
		return nil, fmt.Errorf("该地址（%s）未部署任何合约，无法验证", req.Address)
	}

	bytecode := "0x" + common.Bytes2Hex(onchainCode)

	// 2. 根据验证类型选择不同的 Rust API
	var rustUrl string
	var payload map[string]interface{}

	switch req.VerifyType {
	case "flattened-code", "multi-part":
		for filename, content := range req.SourceFiles {
			req.SourceFiles[filename] = s.PreProcessSolidityCode(content)
		}
		// 使用 multi-part 接口
		rustUrl = s.verifierURL + "/api/v2/verifier/solidity/sources:verify-multi-part"
		payload = map[string]interface{}{
			"bytecode":         bytecode,
			"bytecodeType":     "DEPLOYED_BYTECODE",
			"compilerVersion":  req.CompilerVersion,
			"sourceFiles":      req.SourceFiles,
			"evmVersion":       req.EvmVersion,
			"optimizationRuns": req.OptimizationRuns,
		}

	case "standard-input", "solidity-hardhat", "solidity-foundry":
		// 使用 standard-json 接口
		rustUrl = s.verifierURL + "/api/v2/verifier/solidity/sources:verify-standard-json"
		payload = map[string]interface{}{
			"bytecode":        bytecode,
			"bytecodeType":    "DEPLOYED_BYTECODE",
			"compilerVersion": req.CompilerVersion,
			"input":           req.StandardJsonInput, // 这里是标准 JSON 字符串
		}

	default:
		return nil, fmt.Errorf("不支持的验证方式: %s", req.VerifyType)
	}

	// 3. 发起请求并解析结果 (复用之前的 http.Post 逻辑)
	return s.callRustAndSave(chainID, req.Address, rustUrl, payload, req)
}

// 提取出来的公共请求与存储方法
func (s *Service) callRustAndSave(chainID int, address, url string, payload interface{}, req model.UniversalVerifyRequest) (*model.RustVerifierResponse, error) {
	jsonData, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rustRes model.RustVerifierResponse
	json.NewDecoder(resp.Body).Decode(&rustRes)
	// --- 核心修改：无论成功还是失败，都把地址填进去 ---
	// 使用 common.HexToAddress(...).Hex() 保证返回规范的 Checksum 地址
	rustRes.Address = common.HexToAddress(address).Hex()

	if rustRes.Status == "SUCCESS" {
		// 保存到数据库
		s.saveVerificationResult(chainID, address, &rustRes, req)

	}

	return &rustRes, nil
}

func (s *Service) DecodeTransactionInput(abiStr string, inputData string) (*DecodedInput, error) {
	if abiStr == "" || len(inputData) < 10 { // 0x + 8位Selector
		return nil, nil
	}

	// 1. 解析 ABI 字符串
	contractABI, err := abi.JSON(strings.NewReader(abiStr))
	if err != nil {
		return nil, err
	}

	// 2. 提取 Method ID (前 4 字节)
	dataBytes, _ := hex.DecodeString(strings.TrimPrefix(inputData, "0x"))
	method, err := contractABI.MethodById(dataBytes[:4])
	if err != nil {
		return nil, err
	}

	// 3. 解码参数
	args := make(map[string]interface{})
	err = method.Inputs.UnpackIntoMap(args, dataBytes[4:])
	if err != nil {
		return nil, err
	}

	// 4. 组装成前端好读的格式
	var params []ParamValue
	for _, input := range method.Inputs {
		params = append(params, ParamValue{
			Name:  input.Name,
			Type:  input.Type.String(),
			Value: args[input.Name],
		})
	}

	return &DecodedInput{
		Method: method.Name,
		Params: params,
	}, nil
}

func (s *Service) GetVerifiedContracts(chainID int, tokenType string, searchAddr string, page, pageSize int) (*model.VerifiedContractsPageResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil {
		return nil, 0, err
	}
	repo := blockchain.NewRepository(db)

	// 1. 调用刚才写的 Raw 查询获取数据
	rawList, total, err := repo.GetVerifiedContractsRaw(chainID, tokenType, searchAddr, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	// 2. 统计顶部汇总信息
	stats := &model.VerifiedContractsPageResponse{}
	schemaName := fmt.Sprintf("chain_%d", chainID)
	db.Table(schemaName+".addresses").Where("is_contract = ?", true).Count(&stats.TotalContracts)
	db.Table(schemaName + ".contracts").Where("verified_at IS NOT NULL").Count(&stats.VerifiedCount)
	db.Table(schemaName + ".contracts").Where("timestamp >= NOW() - INTERVAL '24 hours'").Count(&stats.NewContracts24h)
	var allAddrs []string
	for _, v := range rawList {
		allAddrs = append(allAddrs, v.Address)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	// 3. 转换并格式化列表
	var formattedList []model.VerifiedContractResponse
	for _, item := range rawList {
		addressID := identities[strings.ToLower(item.Address)]

		formattedList = append(formattedList, model.VerifiedContractResponse{
			Address:         addressID,
			Name:            item.Name,
			Balance:         s.formatWei(item.Balance, 18),
			CompilerVersion: item.CompilerVersion,
			Language:        item.Language,
			Optimization:    item.Optimization,
			License:         item.License,
			TokenType:       item.TokenType,

			// --- 核心修复：在这里转成 Unix 时间戳 ---
			VerifiedTime: item.VerifiedAt.Unix(),
			LastTxTime:   item.LastActTime.Unix(),

			// 逻辑判断：如果 constructor_args 字符串不为空，则认为有
			ConstructorArgs: item.ConstructorArgs != "",
		})
	}

	stats.List = formattedList
	return stats, total, nil
}

// PreProcessSolidityCode 修复代码格式乱掉（丢失换行符）的问题
func (s *Service) PreProcessSolidityCode(code string) string {
	// 1. 统一换行符，处理 \r\n 为 \n
	code = strings.ReplaceAll(code, "\r\n", "\n")

	// 2. 核心逻辑：修复单行注释导致的“吞噬”问题
	// 找到 // SPDX-License-Identifier: ... 并在其后面强制加换行
	reSPDX := regexp.MustCompile(`(//\s*SPDX-License-Identifier:\s*[^\s\n]+)`)
	code = reSPDX.ReplaceAllString(code, "$1\n")

	// 3. 修复 pragma 和 import 紧跟在注释后面的情况
	// 在 pragma, import, contract, library, interface 前面强制检查换行
	keywords := []string{"pragma solidity", "import", "contract ", "library ", "interface ", "abstract contract"}
	for _, kw := range keywords {
		// 如果关键字前面没有换行符（可能是空格或直接相连），则补一个换行
		// 这是一个保守的修复，防止破坏字符串常量
		code = strings.ReplaceAll(code, ";"+kw, ";\n"+kw)
		code = strings.ReplaceAll(code, "*/"+kw, "*/\n"+kw)

		// 针对你的例子：MITpragma -> MIT\npragma
		if kw == "pragma solidity" {
			code = strings.ReplaceAll(code, "MIT"+kw, "MIT\n"+kw)
			code = strings.ReplaceAll(code, "License"+kw, "License\n"+kw)
		}
	}

	return code
}
