package evm

import (
	"chainscan-backend-evm/pkg/response"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetTokenList 代币列表接口
func (h *Handler) GetTokenList(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))
	tokenType :=c.DefaultQuery("type","all")
	data,total, err := h.service.GetTokenList(chainID, page, size,tokenType)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, size)
}

// GetTokenTransfers 代币转账列表接口
func (h *Handler) GetTokenTransfers(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "25"))

	data,total, err := h.service.GetTokenTransferList(chainID, page, size)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}
	response.SuccessPage(c, data, total, page, size)
}