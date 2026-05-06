package database

import (
	"fmt"
	"log"
	"strings"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

// 简化后的 InitDB，不再需要最后一个 chainIDs 参数
func InitDB(host string, port int, user, password, dbname string) {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=disable",
		host, user, password, dbname, port)
	
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("数据库连接失败: %v", err)
	}

	DB = db
	log.Println("数据库连接成功")

}

// InitMultiDB 初始化多数据库连接（四类链四个数据库）
func InitMultiDB(host string, port int, user, password string) {
	// 初始化 DBManager
	 Mgr = &DBManager{
        Connections: make(map[string]*gorm.DB),
    }


	// 连接主配置数据库
	Mgr.MainDB = connect(host, port, user, password, "chainscan_main")
	if Mgr.MainDB == nil {
		log.Fatal("主配置数据库连接失败")
	}

	// 连接四类链的数据库
	chainTypes := []string{"EVM", "TRON", "SVM", "COSMOS"}
	for _, chainType := range chainTypes {
		dbName := fmt.Sprintf("chainscan_%s", strings.ToLower(chainType))
		db := connect(host, port, user, password, dbName)
		if db == nil {
			log.Fatalf("%s 数据库连接失败", chainType)
		}
		Mgr.Connections[chainType] = db
		log.Printf("%s 数据库连接成功: %s", chainType, dbName)
	}

	log.Println("多数据库连接初始化完成")
}

// connect 建立数据库连接
func connect(host string, port int, user, password, dbname string) *gorm.DB {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=disable",
		host, user, password, dbname, port)
	
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Printf("数据库连接失败 (%s): %v", dbname, err)
		return nil
	}
	return db
}