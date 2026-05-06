package api

import (
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/internal/model"
	"chainscan-backend-evm/pkg/response"
	"strconv"

	"github.com/gin-gonic/gin"
)


func ChainValidator() gin.HandlerFunc{
	return func(c *gin.Context){
		chainIDStr  :=c.Param("chain_id")
		chainID,_   :=strconv.Atoi(chainIDStr)
	
	var cfg model.ChainConfig
	if err := database.Mgr.MainDB.First(&cfg,chainID).Error; err !=nil{
		response.Fail (c,404,"Invalid Chain ID: This chain is not configured")
		c.Abort()
		return
	}

	c.Set("chain_cfg",cfg)
	c.Next()
}

}