package evm

import (
	"chainscan-backend-evm/internal/model"
	"chainscan-backend-evm/pkg/response"
	"strconv"

	"github.com/gin-gonic/gin"
)

// 这里的第二个参数依然是 main.go 传进来的具体对象
func (h *Handler) AddChain(c *gin.Context, scanMgr IChainManager) {
	var req model.AddChainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 400, "参数错误")
		return
	}

	// 传递给 Service
	err := h.service.AdminAddChain(req, scanMgr)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	response.Success(c, "新链已添加")
}

// 逻辑删除
func (h *Handler) DeleteChain(c *gin.Context, scanMgr IChainManager) {
	id, _ := strconv.Atoi(c.Param("id")) // 注意这里的 id 是从 URL 拿的

	err := h.service.AdminDeleteChain(id, scanMgr)
	if err != nil {
		response.Fail(c, 500, "停用失败: "+err.Error())
		return
	}
	response.Success(c, "该链已成功停用并停止扫描")
}

// 修改并重启
func (h *Handler) UpdateChain(c *gin.Context, scanMgr IChainManager) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req model.AddChainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 400, "参数错误")
		return
	}

	err := h.service.AdminUpdateChain(id, req, scanMgr)
	if err != nil {
		response.Fail(c, 500, "更新失败: "+err.Error())
		return
	}
	response.Success(c, "配置已更新并重启扫描器")
}

// 激活并启动扫描
func (h *Handler) ActivateChain(c *gin.Context, scanMgr IChainManager) {
	id, _ := strconv.Atoi(c.Param("id"))

	err := h.service.AdminActivateChain(id, scanMgr)
	if err != nil {
		response.Fail(c, 500, "激活失败: "+err.Error())
		return
	}

	response.Success(c, "该链已成功激活，扫描任务已启动")
}