package response

import (
	"net/http"
	"github.com/gin-gonic/gin"
)

type Result struct{
	Code 		int			  `json:"code"`
	Message		string		  `json:"message"`
	Data		interface{}   `json:"data"`		 
}

func Success(c *gin.Context, data interface{}){
	c.JSON(http.StatusOK,Result{Code: 200,Message: "success",Data: data})
}

func Fail (c *gin.Context,code int,msg string){
	c.JSON(code,Result{Code: code,  Message:msg, Data:nil})
}

type PageInfo struct {
	TotalCount int64 `json:"total_count"` // 总记录数
	TotalPages int   `json:"total_pages"` // 总页数
	Page       int   `json:"page"`        // 当前页码
	Size       int   `json:"size"`        // 每页大小
}

type PageResult struct {
	List       interface{} `json:"list"`
	Pagination PageInfo    `json:"pagination"`
}

// SuccessPage 专门用于分页成功的返回
func SuccessPage(c *gin.Context, list interface{}, total int64, page, size int) {
	// 计算总页数：向上取整
	totalPages := int((total + int64(size) - 1) / int64(size))
	
	Success(c, PageResult{
		List: list,
		Pagination: PageInfo{
			TotalCount: total,
			TotalPages: totalPages,
			Page:       page,
			Size:       size,
		},
	})
}