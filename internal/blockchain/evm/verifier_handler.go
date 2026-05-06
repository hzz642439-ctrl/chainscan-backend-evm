package evm

import (
	"chainscan-backend-evm/internal/model"
	"chainscan-backend-evm/pkg/response"
	"io"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/gin-gonic/gin"
)

func (h *Handler) GetCompilerVersions(c *gin.Context) {
	data, err := h.service.GetSolidityVersions()
	if err != nil {
		response.Fail(c, 503, "验证器服务未启动: "+err.Error())
		return
	}
	response.Success(c, data)
}


// func (h *Handler) VerifySolidityMultiPartFiles(c *gin.Context) {
// 	chainID, _ := strconv.Atoi(c.Param("chain_id"))

// 	// 1. 获取表单中的普通字段
// 	address := c.PostForm("address")
// 	compiler := c.PostForm("compiler_version")
// 	runs, _ := strconv.Atoi(c.PostForm("optimization_runs"))
// 	evmVersion := c.DefaultPostForm("evm_version", "default")

// 	// 2. 解析多文件 (Multipart Form)
// 	form, err := c.MultipartForm()
// 	if err != nil {
// 		response.Fail(c, 400, "文件上传失败")
// 		return
// 	}
// 	files := form.File["files"] // 前端 input 的 name 属性

// 	// 3. 将文件流转换为 map[string]string
// 	sourceFiles := make(map[string]string)
// 	for _, file := range files {
// 		openedFile, err := file.Open()
// 		if err != nil { continue }
// 		content, _ := io.ReadAll(openedFile)
// 		sourceFiles[file.Filename] = string(content) // 文件名作为 Key，内容作为 Value
// 		openedFile.Close()
// 	}

// 	// 4. 组装请求对象
// 	req := model.UserVerifyRequest{
// 		Address:          address,
// 		CompilerVersion:  compiler,
// 		SourceFiles:      sourceFiles, // 这里的 map 包含多个文件了
// 		OptimizationRuns: runs,
// 		EvmVersion:       evmVersion,
// 	}

// 	// 5. 复用之前的 Service 逻辑
// 	result, err := h.service.VerifySolidityMultiPart(chainID, req)
// 	if err != nil {
// 		response.Fail(c, 500, err.Error())
// 		return
// 	}

// 	response.Success(c, result)
// }

func (h *Handler) GetVerificationOptions(c *gin.Context) {
	data, err := h.service.GetVerificationOptions()
	if err != nil {
		response.Fail(c, 500, "获取验证选项失败: "+err.Error())
		return
	}
	response.Success(c, data)
}

// UniversalVerify 万能合约验证入口：支持 JSON 和 Form-Data
func (h *Handler) UniversalVerify(c *gin.Context) {
	// 1. 获取 URL 中的 chain_id
	chainID, _ := strconv.Atoi(c.Param("chain_id"))
	var req model.UniversalVerifyRequest

	contentType := c.ContentType()

	if contentType == "application/json" {
		// --- 场景 A: 处理 JSON 提交 (对应 Apifox 里的 JSON 模式) ---
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, 400, "JSON格式错误: "+err.Error())
			return
		}
		
		if req.SourceCode != "" && (req.SourceFiles == nil || len(req.SourceFiles) == 0) {
			// 初始化 Map 并存入内容，文件名默认为 Contract.sol
			req.SourceFiles = map[string]string{
				"Contract.sol": req.SourceCode,
			}
		}

	} else if strings.Contains(contentType, "multipart/form-data") {
		// --- 场景 B: 处理 Form-Data (对应 Apifox 里的 form-data 模式) ---
		// 1. 初始化 Map，防止序列化为 null 发给 Rust 验证器
		req.SourceFiles = make(map[string]string)

		// 2. 提取文本字段
		req.Address = c.PostForm("address")
		// 1. 获取并校验地址格式
		if !common.IsHexAddress(req.Address) {
    	response.Fail(c, 400, "地址格式非法，请输入标准的 0x 开头 42 位地址")
    	return
		}
		req.VerifyType = c.PostForm("verify_type")
		req.CompilerVersion = c.PostForm("compiler_version")
		req.EvmVersion = c.DefaultPostForm("evm_version", "default")
		req.LicenseType = c.PostForm("license_type")
		
		runsStr := c.DefaultPostForm("optimization_runs", "0")
		req.OptimizationRuns, _ = strconv.Atoi(runsStr)

		// 3. 处理【粘贴的代码文本】(对应 Apifox 参数: source_code)
		if pastedCode := c.PostForm("source_code"); pastedCode != "" {
			req.SourceFiles["Contract.sol"] = pastedCode
		}

		// 4. 处理【直接粘贴的 Standard-JSON 文本】(对应 Apifox 参数: standard_json_input)
		req.StandardJsonInput = c.PostForm("standard_json_input")

		// 5. 解析上传的文件 (Multipart Form)
		form, err := c.MultipartForm()
		if err == nil {
			// A. 处理源码文件上传 (对应 Apifox 参数: files, 类型: file)
			if solFiles := form.File["files"]; len(solFiles) > 0 {
				for _, file := range solFiles {
					f, _ := file.Open()
					content, _ := io.ReadAll(f)
					req.SourceFiles[file.Filename] = string(content)
					f.Close()
				}
			}

			// B. 处理标准 JSON 文件上传 (对应 Apifox 参数: json_file, 类型: file)
			if jsonFiles := form.File["json_file"]; len(jsonFiles) > 0 {
				f, _ := jsonFiles[0].Open()
				content, _ := io.ReadAll(f)
				req.StandardJsonInput = string(content)
				f.Close()
			}
		}
	} else {
		response.Fail(c, 415, "不支持的 Content-Type，请使用 JSON 或 Form-Data")
		return
	}

	// --- 2. 基础必填逻辑校验 ---
	if req.Address == "" || req.VerifyType == "" || req.CompilerVersion == "" {
		response.Fail(c, 400, "缺少必要参数: address, verify_type 或 compiler_version")
		return
	}

	// --- 3. 调用 Service 执行验证逻辑 ---
	result, err := h.service.UniversalVerify(chainID, req)
	if err != nil {
		response.Fail(c, 500, "验证执行出错: "+err.Error())
		return
	}

	// --- 4. 返回结果 ---
	response.Success(c, result)
}

func (h *Handler) GetVerifiedContracts(c *gin.Context) {
	chainID, _ := strconv.Atoi(c.Param("chain_id"))

	// 获取参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "25"))
	tokenType := c.Query("type")      // 如 ERC-20
	searchAddr := c.Query("address")  // 局部搜索

	data, total, err := h.service.GetVerifiedContracts(chainID, tokenType, searchAddr, page, pageSize)
	if err != nil {
		response.Fail(c, 500, err.Error())
		return
	}

	// 使用分页响应封装
	response.SuccessPage(c, data, total, page, pageSize)
}

