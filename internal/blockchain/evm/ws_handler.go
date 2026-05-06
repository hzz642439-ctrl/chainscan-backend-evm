package evm

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"chainscan-backend-evm/internal/common/redis"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// 定义 WebSocket 升级器
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // 开发环境允许跨域，生产环境建议限制域名
	},
}

// WatchAddressTxs 监听特定地址的新交易通知
func (h *Handler) WatchAddressTxs(c *gin.Context) {
	address := strings.ToLower(c.Param("address"))
	chainID := c.Param("chain_id")

	// 1. 升级 HTTP 连接为 WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("[%s] WebSocket 升级失败: %v", chainID, err)
		return
	}
	defer conn.Close()

	// 2. 订阅 Redis 中对应地址的频道
	// 频道名需与 EVMWorker 中的 Publish 保持一致
	pubsub := redis.RDB.Subscribe(c.Request.Context(), fmt.Sprintf("chainscan:evm:ws:addr:%s", address))
	defer pubsub.Close()

	log.Printf("[%s] 用户开始监听地址: %s", chainID, address)

	// 3. 心跳检测逻辑：防止连接因长时间无消息被网关（如 Nginx）断开
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	// 4. 读取 Redis 频道并推送
	ch := pubsub.Channel()

	for {
		select {
		case msg := <-ch:
			// 收到来自 Redis 的新交易信号
			if err := conn.WriteMessage(websocket.TextMessage, []byte(msg.Payload)); err != nil {
				log.Printf("WS 推送失败 (用户可能已关闭页面): %v", err)
				return
			}

		case <-ticker.C:
			// 发送 Ping 消息保持连接
			if err := conn.WriteMessage(websocket.PingMessage, []byte{}); err != nil {
				return
			}

		case <-c.Request.Context().Done():
			// 如果 Gin 的 Context 结束（如用户关闭连接）
			return
		}
	}
}

// WatchGlobalTxs 监听全网新交易通知 (用于主交易列表页)
func (h *Handler) WatchGlobalTxs(c *gin.Context) {
	chainID := c.Param("chain_id")

	// 1. 升级连接
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// 2. 订阅全网频道 (不带地址，带链 ID)
	channel := fmt.Sprintf("chainscan:evm:ws:global:txs:%s", chainID)
	pubsub := redis.RDB.Subscribe(c.Request.Context(), channel)
	defer pubsub.Close()

	// 3. 循环转发消息
	ch := pubsub.Channel()
	for {
		select {
		case msg := <-ch:
			// 转发消息给前端
			if err := conn.WriteMessage(websocket.TextMessage, []byte(msg.Payload)); err != nil {
				return
			}
		case <-c.Request.Context().Done():
			return
		}
	}
}

// WatchGlobalBlocks 监听全网新区块通知 (用于第一页区块列表实时更新)
func (h *Handler) WatchGlobalBlocks(c *gin.Context) {
	chainID := c.Param("chain_id")

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// 订阅 Redis 全局区块频道
	channel := fmt.Sprintf("chainscan:evm:ws:global:blocks:%s", chainID)
	pubsub := redis.RDB.Subscribe(c.Request.Context(), channel)
	defer pubsub.Close()
	
	// 心跳保活
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	ch := pubsub.Channel()
	for {
		select {
		case msg := <-ch:
			// 转发处理好的 NEW_BLOCK 数据给前端
			if err := conn.WriteMessage(websocket.TextMessage, []byte(msg.Payload)); err != nil {
				return
			}
		case <-ticker.C:
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case <-c.Request.Context().Done():
			return
		}
	}
}
