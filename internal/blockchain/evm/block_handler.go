package evm

import (
	"chainscan-backend-evm/pkg/response"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service // 直接使用 Service 类型，不需要导入
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetBlocks(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))

	// 调用 Service
	blocks, total, err := h.service.GetBlockList(chainID, page, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": blocks, "total": total})
}

func (h *Handler) GetBlockList(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	data, total, err := h.service.GetFormattedBlockList(chainID, page, size)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, size)

}

func (h *Handler) GetFormattedBlockList(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	data, total, err := h.service.GetFormattedBlockList(chainID, page, size)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, size)
}

func (h *Handler) GetBlockOverviewStatus(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))

	data, err := h.service.GetChainOverview(chainID)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(c, data)
}

func (h *Handler) GetTranscationList(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	data, total, err := h.service.GetTransactionList(chainID, page, size)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessPage(c, data, total, page, size)

}

func (h *Handler) GetTransactionOverview(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))

	data, err := h.service.GetTransactionOverview(chainID)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(c, data)
}

func (h *Handler) GetInternalTxsList(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))

	if page*size > 10000 {
		response.Fail(c, 400, "Only the last 10,000 records are available")
	}

	data, total, err := h.service.GetInternalTxList(chainID, page, size)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, size)
}

func (h *Handler) GetTopAccounts(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	if page*size > 10000 {
		response.Fail(c, 400, "Only the last 10,000 records are available")

	}
	data,total, err := h.service.GetTopAccounts(chainID, page, size)
	if err != nil {
		response.Fail(c, 500, err.Error())
	}
	response.SuccessPage(c, data, total, page, size)
}

func (h *Handler) VerifyContract(c *gin.Context) {
	// var req VerifyContractRequest
	// if err := c.ShouldBindJSON(&req); err != nil {
	//     response.Fail(c, 400, "参数错误")
	//     return
	// }

	// // 这里是伪代码逻辑：
	// // 1. 调用 eth_getCode 拿链上 Bytecode
	// // 2. 调用 solc 编译 req.SourceCode
	// // 3. 比对 Bytecode

	// success := true // 假设比对成功
	// if success {
	//     // 保存到 contracts 表
	//     // 同时修改 addresses 表的 is_verified = true
	//     response.Success(c, "验证成功")
	// } else {
	//     response.Fail(c, 400, "字节码比对失败")
	// }
}


func (h *Handler) GetDepositList(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	data,total, err := h.service.GetDepositList(chainID, page, size)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, size)
}

func (h *Handler) GetWithdrawalList(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	data,total, err := h.service.GetWithdrawalList(chainID, page, size)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, size)
}

func (h *Handler) GetTxTokenTransfers(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	hash := c.Param("hash")
	tokenType := c.Query("type") // 获取 ?type=erc20

	data, err := h.service.GetTxTokenTransfers(chainID, hash,tokenType)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.Success(c, data)
}

func (h *Handler) UniversalSearch(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	// 从 Query 参数获取，例如 /search?q=0x...
	q := c.Query("serch_query")

	if q == "" {
		response.Fail(c, 400, "Query parameter 'q' is required")
		return
	}

	result, err := h.service.UniversalSearch(chainID, q)
	if err != nil {
		response.Fail(c, 404, "No results found for: "+q)
		return
	}

	response.Success(c, result)
}

func (h *Handler) GetSearchSuggestions(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	q := c.Query("serch_query")

	// 至少输入 2 个字符再开始联想，节省性能
	if len(q) < 2 {
		response.Success(c, []interface{}{})
		return
	}

	results, err := h.service.GetSearchSuggestions(chainID, q)
	if err != nil {
		response.Success(c, []interface{}{}) // 报错也返空，不干扰 UI
		return
	}

	response.Success(c, results)
}

func (h *Handler) GetChainStats(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))

	data, err := h.service.GetHomePageDetailedStats(chainID)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.Success(c, data)
}
func (h *Handler) GetPendingTransactions(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	
	// 接收分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))

	data, total, err := h.service.GetPendingTransactionList(chainID, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	// 返回带分页元数据的结果
	response.SuccessPage(c, data, total, page, pageSize)
}

