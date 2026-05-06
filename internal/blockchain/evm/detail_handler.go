package evm

import (
	"chainscan-backend-evm/pkg/response"
	"log"
	"strconv"


	"github.com/gin-gonic/gin"
)

// GetTransactionDetail 处理单笔交易详情请求
func (h *Handler) GetTransactionDetail(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	hash := c.Param("hash")

	if hash == "" {
		response.Fail(c, 400, "Transaction hash is required")
		return
	}

	data, err := h.service.GetTransactionDetail(chainID, hash)
	if err != nil {
		log.Printf("Detail Error: %v", err)
		response.Fail(c, 404, "Transaction not found")
		return
	}

	response.Success(c, data)
}

func (h *Handler) GetTxInternalTxs(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	hash := c.Param("hash")

	data, err := h.service.GetTxInternalTxs(chainID, hash)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.Success(c, data)
}

func (h *Handler) GetTxLogs(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	hash := c.Param("hash")

	// 基础哈希长度校验
	if len(hash) != 66 {
		response.Fail(c, 400, "Invalid transaction hash")
		return
	}

	data, err := h.service.GetTxLogs(chainID, hash)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.Success(c, data)
}

func (h *Handler) GetTxState(c *gin.Context) {
	// 1. 获取 URL 中的 chain_id 和 hash
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	hash := c.Param("hash")

	// 2. 基础哈希长度校验 (0x + 64个字符 = 66)
	if len(hash) != 66 {
		response.Fail(c, 400, "Invalid transaction hash")
		return
	}

	// 3. 调用 Service 获取聚合后的状态变动数据 (Native + Tokens)
	data, err := h.service.GetTransactionState(chainID, hash)
	if err != nil {
		// 记录错误日志并返回
		response.Fail(c, 500, "Failed to get transaction state: "+err.Error())
		return
	}

	// 4. 返回成功响应
	// 如果 data 是 nil，Success 会返回空数组 [] 给前端，方便前端处理
	response.Success(c, data)
}

func (h *Handler) GetAddressOverview(c *gin.Context) {
	// 1. 获取 URL 中的 chain_id 和 address
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 2. 基础校验：地址长度必须是 42 位 (0x... 开头)
	if len(address) != 42 {
		response.Fail(c, 400, "Invalid address format")
		return
	}

	// 3. 调用 Service 获取地址概览统计
	data, err := h.service.GetAddressOverview(chainID, address)
	if err != nil {
		// 记录内部错误并返回
		response.Fail(c, 500, "Failed to fetch address overview: "+err.Error())
		return
	}

	// 4. 返回成功响应
	response.Success(c, data)
}

func (h *Handler) GetAddressTransactions(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 获取 Query 参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))
	direction := c.DefaultQuery("direction", "all") // all, in, out

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid address format")
		return
	}

	// 调用 Service
	data, total, err := h.service.GetAddressTransactions(chainID, address, direction, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	// 使用分页封装返回
	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetAddressTokenTransfers(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 获取分页和筛选参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))
	tokenType := c.DefaultQuery("type", "all") // erc20, erc721, erc1155

	data, total, err := h.service.GetAddressTokenTransfers(chainID, address, tokenType, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetAddressTokenPortfolio(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 1. 获取分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	// 2. [新增] 获取协议筛选参数 (erc20, erc721)
	tokenType := c.DefaultQuery("type", "all")

	// 3. 调用 Service
	data, total, err := h.service.GetAddressTokenPortfolio(chainID, address, tokenType, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetAddressInternalTransactions(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 获取分页和筛选
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))
	direction := c.DefaultQuery("direction", "all") // all, in, out

	data, total, err := h.service.GetAddressInternalTransactions(chainID, address, direction, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetAddressBalanceHistory(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	data, total, err := h.service.GetAddressBalanceHistory(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetBlockDetail(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	// height_or_hash 可以是数字高度，也可以是 0x 开头的哈希
	param := c.Param("height_or_hash")

	data, err := h.service.GetBlockDetail(chainID, param)
	if err != nil {
		response.Fail(c, 500, "Block not found or "+err.Error())
		return
	}

	response.Success(c, data)
}

func (h *Handler) GetBlockTransactions(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	
	// 1. 必须和路由里的 :height_or_hash 对应
	param := c.Param("height_or_hash") 

	// 获取分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	// 2. 直接复用现有的 Service 获取区块详情。
	// 这样做最稳：它内部已经处理好了 Hash 和 Height 的自动识别
	blockInfo, err := h.service.GetBlockDetail(chainID, param)
	if err != nil {
		response.Fail(c, 404, "Block not found")
		return
	}

	// 3. 拿到 blockInfo 里的真正 Height（uint64），去查交易
	data, total, err := h.service.GetBlockTransactions(chainID, blockInfo.Height, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}
func (h *Handler) GetBlockInternalTransactions(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	
	// 1. 万能参数：支持高度或哈希
	param := c.Param("height_or_hash") 

	// 2. 获取分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	// 3. 复用 GetBlockDetail 换取准确高度
	blockInfo, err := h.service.GetBlockDetail(chainID, param)
	if err != nil {
		response.Fail(c, 404, "Block not found")
		return
	}

	// 4. 调用 Service 获取数据
	data, total, err := h.service.GetBlockInternalTransactions(chainID, blockInfo.Height, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetBlockWithdrawals(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	// 1. 获取万能参数 (高度或哈希)
	param := c.Param("height_or_hash")

	// 2. 分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))

	// 3. 复用 GetBlockDetail 换取准确高度
	blockInfo, err := h.service.GetBlockDetail(chainID, param)
	if err != nil {
		response.Fail(c, 404, "Block not found")
		return
	}

	// 4. 调用 Service
	data, total, err := h.service.GetBlockWithdrawals(chainID, blockInfo.Height, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetContractOverview(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid contract address")
		return
	}

	data, err := h.service.GetContractOverview(chainID, address)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.Success(c, data)
}

func (h *Handler) GetContractCode(c*gin.Context){
	chainID,_ :=strconv.Atoi(c.Param("chain_id"))
	address 	  :=c.Param("address")

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid contract address")
		return
	}
	data,err:=h.service.GetContractCode(chainID, address)
	if err !=nil{
		response.Fail(c,500,err.Error())
		return
	}
	response.Success(c,data)
}

func (h *Handler) GetContractTransactions(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid address")
		return
	}

	data, total, err := h.service.GetContractTransactions(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	// 统一分页响应格式
	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetContractTokenTransfers(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 分页与筛选参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))
	tokenType := c.DefaultQuery("type", "all") // erc20, erc721

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid contract address")
		return
	}

	data, total, err := h.service.GetContractTokenTransfers(chainID, address, tokenType, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetContractHeldTokens(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))
	tokenType := c.DefaultQuery("type", "all")

	header, list, total, err := h.service.GetContractTokenPortfolio(chainID, address, tokenType, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	// 将顶部汇总数据塞入分页响应的自定义元数据中，或者直接返回组合对象
	// 建议组合返回
	c.JSON(200, gin.H{
		"code": 200,
		"message": "success",
		"data": gin.H{
			"header": header,
			"list": gin.H{
				"items":      list,
				"total":      total,
				"page":       page,
				"page_size":  pageSize,
				"total_page": (total + int64(pageSize) - 1) / int64(pageSize),
			},
		},
	})
}

func (h *Handler) GetAddressAllActivities(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))

	data, total, err := h.service.GetUnifiedActivities(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetContractInternalTxs(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 获取分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid contract address")
		return
	}

	data, total, err := h.service.GetContractInternalTxs(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	// 返回统一的分页格式
	response.SuccessPage(c, data, total, page, pageSize)
}
func (h *Handler) GetContractBalanceHistory(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid address")
		return
	}

	data, total, err := h.service.GetContractBalanceHistory(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

func (h *Handler) GetContractLogs(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid contract address")
		return
	}

	data, total, err := h.service.GetContractLogs(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

// GetTokenOverview 处理代币详情页顶部的核心统计卡片
func (h *Handler) GetTokenOverview(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address") // 代币合约地址

	// 1. 基础校验
	if len(address) != 42 {
		response.Fail(c, 400, "Invalid token address")
		return
	}

	// 2. 调用 Service 获取统计数据 (Name, Symbol, Supply, Holders, etc.)
	data, err := h.service.GetTokenDetailOverview(chainID, address)
	if err != nil {
		response.Fail(c, 500, "Failed to get token overview: "+err.Error())
		return
	}

	response.Success(c, data)
}

// GetTokenDetailTransfers 处理代币详情页底部的转账流水列表
func (h *Handler) GetTokenDetailTransfers(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 1. 获取分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	// 2. 调用 Service 获取分页转账列表
	list, total, err := h.service.GetTokenDetailTransfers(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, "Failed to get token transfers: "+err.Error())
		return
	}

	// 3. 返回统一分页响应
	response.SuccessPage(c, list, total, page, pageSize)
}

func (h *Handler) GetTokenDetails(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	// 获取分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	// 调用聚合 Service
	data, err := h.service.GetTokenFullDetails(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	// 直接返回 data 即可
	response.Success(c, data)
}

func (h *Handler) GetTokenHolders(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid token address")
		return
	}

	data, total, err := h.service.GetTokenHolders(chainID, address, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, pageSize)
}

// GetTokenContractCode 获取代币背后的合约代码详情
func (h *Handler) GetTokenContractCode(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	address := c.Param("address")

	if len(address) != 42 {
		response.Fail(c, 400, "Invalid token address")
		return
	}

	// 核心：直接调用已有的 GetContractCode Service
	data, err := h.service.GetContractCode(chainID, address)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.Success(c, data)
}
