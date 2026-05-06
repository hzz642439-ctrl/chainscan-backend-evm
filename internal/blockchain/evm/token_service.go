package evm

import (
	"chainscan-backend-evm/internal/blockchain"
	"chainscan-backend-evm/internal/model"
	"context"
	"fmt"
	"strings"

)

// 代币列表响应
type TokenListResponse struct {
	Token     string `json:"token"`      // 名字 (符号)
	Address   model.AddressIdentity`json:"address"`
	Price     string `json:"price"`
	MarketCap string `json:"market_cap"`
	Holders   int64  `json:"holders"`
	Tokentype string `json:"token_type"`
}

// 转账列表响应
type TokenTransferResponse struct {
	Hash      string `json:"txn_hash"`
	Method    string `json:"method"`
	Block     uint64 `json:"block"`
	Age       string `json:"age"`
	Timestamp int64  `json:"timestamp"`
	From      model.AddressIdentity `json:"from"`
	To        model.AddressIdentity `json:"to"`
	Value     string `json:"value"`
	TokenInfo string `json:"token_info"` // 代币名称
	TokenID   string `json:"token_id"`
}

// GetTokenList 获取代币列表
func (s *Service) GetTokenList(chainID int, page, size int,tokenType string) ([]TokenListResponse, int64,error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil { return nil,0, err }
	repo := blockchain.NewRepository(db)

	tokens,total, err := repo.GetTokenList(chainID, page, size,tokenType)
	if err != nil { return nil,0, err }

	var allAddrs []string
	for _, a := range tokens {
		allAddrs = append(allAddrs, a.Address)
	}
	identities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []TokenListResponse
	for _, t := range tokens {
		// 统计持有人数
		holders, _ := repo.GetTokenHoldersCount(chainID, t.Address)
		AddrsID :=identities[strings.ToLower(t.Address)]
		price := ""
		if t.Price != "0" && t.Price != "" {
			price = "$" + t.Price // 如果有价格，可以带个符号
		}

		marketCap := ""
		if t.MarketCap != "0" && t.MarketCap != "" {
			marketCap = "$" + t.MarketCap
		}

		resp = append(resp, TokenListResponse{
			Token:     fmt.Sprintf("%s (%s)", t.Name, t.Symbol),
			Address:   AddrsID ,
			Price:     price, // 预留
			MarketCap: marketCap, // 预留
			Holders:   holders,
			Tokentype: t.Type,
		})
	}
	return resp,total, nil
}

func (s *Service) GetTokenTransferList(chainID int, page, size int) ([]TokenTransferResponse, int64, error) {
	db, _, err := s.getChainContext(chainID)
	if err != nil { return nil, 0, err }
	repo := blockchain.NewRepository(db)

	// 1. 获取强类型原始数据
	rawList, total, err := repo.GetTokenTransfers(chainID, page, size)
	if err != nil { return nil, 0, err }

	var allAddrs []string
	for _, t := range rawList{
		allAddrs = append(allAddrs, t.FromAddress)
		if t.ToAddress != "" {
			allAddrs = append(allAddrs, t.ToAddress)
		}
	}
	dentities := s.IdentifyAddresses(context.Background(), chainID, allAddrs)

	var resp []TokenTransferResponse
	for _, item := range rawList {
		fromAddrID :=dentities[strings.ToLower(item.FromAddress)]
		toAddrID   :=dentities[strings.ToLower(item.ToAddress)]
		// --- A. 格式化代币类型 ---
		tType := strings.ToUpper(item.TType)
		if tType == "" { tType = "ERC20" }

		// --- B. 处理金额显示逻辑 ---
		displayValue := ""
		// 遵循之前的规则：NFT 价值传空，ERC20 换算精度
		if strings.Contains(tType, "721") || strings.Contains(tType, "1155") {
			displayValue = "" 
		} else {
			// item.Amount 现在是安全的字符串，直接传入 formatWei
			displayValue = s.formatWei(item.Amount, item.Decimals) + " " + item.Symbol
		}

		// --- C. 组装响应 ---
		resp = append(resp, TokenTransferResponse{
			Hash:      item.Hash,
			Method:    item.Method,
			Block:     item.BlockHeight,
			Age:       formatAge(item.Timestamp), // 假设你有这个函数
			Timestamp: item.Timestamp.Unix()	,
			From:      fromAddrID,
			To:        toAddrID,
			Value:     displayValue,
			TokenInfo: fmt.Sprintf("%s (%s)", item.TokenName, item.Symbol),
			TokenID:   item.TokenID,
		})
	}
	return resp, total, nil
}



