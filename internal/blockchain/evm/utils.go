package evm

import (
	"chainscan-backend-evm/internal/model"
	"math/big"
	"strings"
	"time"
)

// MethodDict 定义常用方法字典
var MethodDict = map[string]string{
	// ERC-20 / ERC-721 / ERC-1155 常用
	"0xa9059cbb": "Transfer",
	"0x095ea7b3": "Approve",
	"0x23b872dd": "Transfer From",
	"0x70a08231": "Balance Of",
	
	// DeFi / 质押 常用
	"0xd0e30db0": "Deposit",
	"0x2e1a7d4d": "Withdraw",
	"0x4296691b": "Seek",
	"0xe8e33700": "Add Liquidity",
	"0xf30560db": "Remove Liquidity",
	"0x38ed1739": "Swap Tokens",
	
	// 系统 / 代理合约常用
	"0x5c19a95c": "Delegated Call",
	"0x8b657a24": "Execute",
}

type CallTrace struct{
		Type 		string			`json:"type"`
		From 		string			`json:"from"`
		To      	string			`json:"to"`
		Value 		string			`json:"Value"`
		Gas			string			`json:"gas"`
		GasUsed 	string			`json:"gasUsed"`
		Error   string      `json:"error"` // <--- 【关键】捕获错误信息
		Calls		[]CallTrace		`json:"calls"`
}

var (
	// ERC20 标准函数哈希 (Method ID)
	funcName        = []byte{0x06, 0xfd, 0xde, 0x03} // name()
	funcSymbol      = []byte{0x95, 0xd8, 0x9b, 0x41} // symbol()
	funcDecimals    = []byte{0x31, 0x3c, 0xe5, 0x67} // decimals()
	funcTotalSupply = []byte{0x18, 0x16, 0x0d, 0xdd} // totalSupply()

)

// ParseMethod 解析交易的方法名
func ParseMethod(inputData string, toAddress string) string {
	// 1. 如果没有接收者，说明是合约部署
	if toAddress == "" || toAddress == "0x" || toAddress == "0x0000000000000000000000000000000000000000" {
		return "Contract Creation"
	}

	// 2. 如果输入数据为空 (0x)，说明是单纯的原生币(ETH/BNB/pETH)转账
	// 在 Blockscout 中，这种情况 Method 列通常是空白的
	if inputData == "" || inputData == "0x" {
		return "" // 返回空白
	}

	// 3. 处理合约调用 (Contract Call)
	cleanInput := strings.TrimPrefix(inputData, "0x")
	
	// 如果数据长度不足以构成一个方法签名（至少4字节/8位），通常视为未定义的调用
	if len(cleanInput) < 8 {
		return "" // 或者返回 "Execute"
	}

	// 截取前 4 字节 (8 个十六进制字符)
	methodID := "0x" + cleanInput[:8]

	// 4. 查字典匹配常用方法
	if name, ok := MethodDict[methodID]; ok {
		return name
	}

	// 5. 如果字典里没有，则直接返回原始 MethodID (如 0x1234abcd)
	// 这样用户在界面上能看到这是一个未知的合约方法
	return methodID
}
//定义递归解析 callTracer 的逻辑
func FlattenTraces(trace CallTrace, chainID int, parentHash string, height uint64, ts time.Time, txStatus int, index *int) []model.InternalTransaction {
	var results []model.InternalTransaction

	// --- 1. 修改：判断执行状态 ---
	// 逻辑：如果主交易整体失败(txStatus == 0)，或者这一层调用本身报错(trace.Error != "")，
	// 则该内部交易标记为失败(0)
	status := 1
	if txStatus == 0 || (trace.Error != "" && trace.Error != "<nil>") {
		status = 0
	}

	// 2. 解析 Value (保持不变)
	valStr := "0"
	if trace.Value != "" && trace.Value != "0x" && trace.Value != "0x0" {
		v, ok := new(big.Int).SetString(strings.TrimPrefix(trace.Value, "0x"), 16)
		if ok {
			valStr = v.String()
		}
	}

	// 3. 定义过滤器 (保持不变)
	hasValue := valStr != "0" && valStr != ""
	isContractAction := trace.Type == "CREATE" || trace.Type == "CREATE2" || trace.Type == "SELFDESTRUCT"
	isLogicalCall := trace.Type == "DELEGATECALL" || trace.Type == "STATICCALL" || trace.Type == "CALL"

	// 4. 只有满足条件的才记录
	if hasValue || isContractAction || isLogicalCall {
		results = append(results, model.InternalTransaction{
			ChainID:     chainID,
			ParentHash:        strings.ToLower(parentHash), // 建议字段名改为 Hash 保持一致
			CallIndex:   *index,                     
			BlockHeight: height,
			Type:    trace.Type,                 // 建议改为 CallType 或 Type
			FromAddress: strings.ToLower(trace.From), 
			ToAddress:   strings.ToLower(trace.To),   
			Value:       valStr,
			Status:      status, // 存入综合计算后的状态
			Timestamp:   ts,
		})
		*index++
	}

	// 5. 修改：递归处理子调用 (带上 txStatus 参数)
	for _, child := range trace.Calls {
		// 递归时必须透传主交易状态
		childResults := FlattenTraces(child, chainID, parentHash, height, ts, txStatus, index)
		results = append(results, childResults...)
	}

	return results
}

