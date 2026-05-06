package database

import (
	"fmt"
	"gorm.io/gorm"
)

// DBManager 结构体定义（全包仅此一份）
type DBManager struct {
	Connections map[string]*gorm.DB // 系列库连接：EVM, TRON...
	MainDB      *gorm.DB            // 主配置库连接：chainscan_main
}

// Mgr 全局单例变量（全包仅此一份）
var Mgr *DBManager

// GetDB 获取对应系列的数据库连接
func (m *DBManager) GetDB(series string) (*gorm.DB, error) {
	db, ok := m.Connections[series]
	if !ok {
		return nil, fmt.Errorf("不支持的系列：%s", series)
	}
	return db, nil
}