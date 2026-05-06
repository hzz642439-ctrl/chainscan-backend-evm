package api

import (
	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/blockchain/evm" // 引入 evm 子包
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/pkg/response"
	"log"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes 将本模块的路由注册到传入的分组中
func NewRouter(verifierURL string,scanMgr evm.IChainManager) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		log.Printf("Panic recovered: %v", recovered)
		response.Fail(c, 500, "Server Internal Error (Panic)")
	}))

    // 2. 跨域配置 (核心部分)
    r.Use(cors.New(cors.Config{
        // 允许的来源列表
        // 开发阶段可以填 "*"，但上线后建议改为具体域名，如 "https://yourscan.com"
        AllowOrigins:     []string{"*"}, 
        
        // 允许的 HTTP 方法
        AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
        
        // 允许的 Header 头部
        // 必须包含 Content-Type，否则 JSON 请求会失败
        // 如果以后有登录功能，还需加上 Authorization
        AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Requested-With"},
        
        // 允许浏览器读取的 Header 头部
        ExposeHeaders:    []string{"Content-Length"},
        
        // 是否允许发送 Cookie 等凭证
        AllowCredentials: true,
        
        // 预检请求（OPTIONS）的缓存时间，设置为 12 小时可以减少非必要的网络请求
        MaxAge:           12 * time.Hour,
    }))

	evmDB, _ := database.Mgr.GetDB("EVM")
	evmRepo := blockchain.NewRepository(evmDB)
	evmSvc := evm.NewService(evmRepo, verifierURL)
	evmHdl := evm.NewHandler(evmSvc)

	// --- TRON 模块初始化 (未来) ---
	// tronDB, _ := database.Mgr.GetDB("TRON")
	// tronRepo := blockchain.NewRepository(tronDB)
	// tronSvc := tron.NewService(tronRepo)
	// tronHdl := tron.NewHandler(tronSvc)

	v1 := r.Group("/api/v1")
	{	
		adminGroup := v1.Group("/admin")
		{
    		adminGroup.POST("/add_chain", func(c *gin.Context) {
        		evmHdl.AddChain(c, scanMgr)
    		})
			// 修改链配置 (PUT)
			adminGroup.PUT("/update_chain/:id", func(c *gin.Context) {
				evmHdl.UpdateChain(c, scanMgr)
			})
				
				// 停用链 (DELETE)
			adminGroup.DELETE("/delete_chain/:id", func(c *gin.Context) {
				evmHdl.DeleteChain(c, scanMgr)
			})

			adminGroup.POST("/activate_chain/:id", func(c *gin.Context) {
					evmHdl.ActivateChain(c, scanMgr)
				})

		}

		// v1.GET("/ping", func(c *gin.Context) { c.JSON(200, gin.H{"message": "pong"}) })
		evmGroup := v1.Group("/evm/:chain_id", ChainValidator())
		{
			evmGroup.GET("/search", evmHdl.UniversalSearch)
			evmGroup.GET("/search_suggestions", evmHdl.GetSearchSuggestions)
			evmGroup.GET("/get_chainstats", evmHdl.GetChainStats)
			blocksGroup := evmGroup.Group("/blocks")
			{
				blocksGroup.GET("get_blocks", evmHdl.GetBlocks)
				blocksGroup.GET("get_blcok_overview", evmHdl.GetBlockOverviewStatus)
				blocksGroup.GET("get_formatted_blocklist", evmHdl.GetFormattedBlockList)
				blocksGroup.GET("get_transcation_list", evmHdl.GetTranscationList)
				blocksGroup.GET("get_transcation_pending", evmHdl.GetPendingTransactions)
				blocksGroup.GET("get_transcation_overview", evmHdl.GetTransactionOverview)
				blocksGroup.GET("get_internaltxs", evmHdl.GetInternalTxsList)
				blocksGroup.GET("get_top_accounts", evmHdl.GetTopAccounts)
				blocksGroup.GET("get_verified_contractlist", evmHdl.GetVerifiedContracts)
				blocksGroup.GET("get_deposits", evmHdl.GetDepositList)
				blocksGroup.GET("get_withdrawals", evmHdl.GetWithdrawalList)

				// --- 新增：全网交易通知 ---
				blocksGroup.GET("/ws_global_notify", evmHdl.WatchGlobalTxs)
				blocksGroup.GET("/ws_block", evmHdl.WatchGlobalBlocks)
			}
			tokenGroup := evmGroup.Group("/token")
			{
				// 获取所有代币列表 (Token List)
				tokenGroup.GET("/get_token_list", evmHdl.GetTokenList)

				// 获取所有代币转账流水 (Token Transfers)
				tokenGroup.GET("/get_token_transfers", evmHdl.GetTokenTransfers)
			}

			detailGroup := evmGroup.Group("/detail")
			{
				txDetail := detailGroup.Group("/tx/:hash")
				{
					txDetail.GET("/get_transaction_detail", evmHdl.GetTransactionDetail)
					txDetail.GET("/get_txtokentransfers", evmHdl.GetTxTokenTransfers)
					txDetail.GET("/get_internaltxs", evmHdl.GetTxInternalTxs)
					txDetail.GET("/get_logs", evmHdl.GetTxLogs)
					txDetail.GET("/get_state", evmHdl.GetTxState)

				}
				addressDetail := detailGroup.Group("/address/:address")
				{
					// 获取地址概览信息 (余额、交易统计等)
					addressDetail.GET("/get_overview", evmHdl.GetAddressOverview)
					// 交易列表 (分页 + 筛选)
					addressDetail.GET("/get_transactions", evmHdl.GetAddressTransactions)
					addressDetail.GET("/ws_tx_notify", evmHdl.WatchAddressTxs)
					addressDetail.GET("/get_token_transfers", evmHdl.GetAddressTokenTransfers)
					addressDetail.GET("/get_token_balances", evmHdl.GetAddressTokenPortfolio)
					addressDetail.GET("/get_internaltxs", evmHdl.GetAddressInternalTransactions)
					addressDetail.GET("/get_balance_history", evmHdl.GetAddressBalanceHistory)
					addressDetail.GET("/activities", evmHdl.GetAddressAllActivities)
				}
				blockDetail := detailGroup.Group("/block/:height_or_hash")
				{
					blockDetail.GET("/get_detail", evmHdl.GetBlockDetail)
					// 2. 新增：区块下的交易列表 (分页)
					blockDetail.GET("/get_transactions", evmHdl.GetBlockTransactions)
					blockDetail.GET("/get_internaltxs", evmHdl.GetBlockInternalTransactions)
					blockDetail.GET("/get_withdrawals", evmHdl.GetBlockWithdrawals)
				}
				contractDetail := detailGroup.Group("/contract/:address")
				{
					// --- 修改为这个接口 ---
					contractDetail.GET("/get_overview", evmHdl.GetContractOverview)
					contractDetail.GET("/get_contract_code",evmHdl.GetContractCode)
					// --- 新增：合约下的交易列表 ---
					contractDetail.GET("/get_transactions", evmHdl.GetContractTransactions)
					contractDetail.GET("/get_token_transfers", evmHdl.GetContractTokenTransfers)
					contractDetail.GET("/get_tokens", evmHdl.GetContractHeldTokens)
					contractDetail.GET("/get_internaltxs", evmHdl.GetContractInternalTxs)
					contractDetail.GET("/get_balance_history", evmHdl.GetContractBalanceHistory)
					contractDetail.GET("/get_logs", evmHdl.GetContractLogs)

				}
				tokenDetailGroup := detailGroup.Group("/token/:address")
				{
					// 获取代币顶部核心统计 (Max Supply, Holders, Transfers Count)
					tokenDetailGroup.GET("/get_overview", evmHdl.GetTokenOverview)
				
					// 获取该代币的所有转账流水 (Tab 1)
					tokenDetailGroup.GET("/get_transfers", evmHdl.GetTokenDetailTransfers)
					// 一个接口拿全所有数据
					tokenDetailGroup.GET("/get_details", evmHdl.GetTokenDetails)
					// 💡 预留：获取该代币的所有持有人列表 (Tab 2)
					// tokenDetailGroup.GET("/get_holders", evmHdl.GetTokenHolders)
					tokenDetailGroup.GET("/get_holders", evmHdl.GetTokenHolders)
					tokenDetailGroup.GET("/get_code", evmHdl.GetContractCode)
					tokenDetailGroup.GET("/get_contract_code",evmHdl.GetContractCode)
				}
				verifyGroup := evmGroup.Group("/verifier")
			{
				// 获取版本列表 (之前写的)
				verifyGroup.GET("/versions", evmHdl.GetCompilerVersions)
				
				// --- 新增：提交源码验证 ---
				// 路径：POST /api/v1/evm/:chain_id/verifier/solidity/multi-part
				verifyGroup.POST("/verify", evmHdl.UniversalVerify)

				// 获取所有初始化选项 (版本、协议、方式)
				verifyGroup.GET("/config", evmHdl.GetVerificationOptions)
			}
			}

		}

	}
	return r
}
