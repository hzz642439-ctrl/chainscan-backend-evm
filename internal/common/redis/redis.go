package redis

import (
	"context"
	"github.com/redis/go-redis/v9"
	"log"
)

var RDB *redis.Client

func InitRedis(addr,password string, db int){
	RDB = redis.NewClient(&redis.Options{
		Addr:			addr,
		Password:		password,
		DB:				db,	
	})
	if err := RDB.Ping(context.Background()).Err();err!=nil{
		log.Fatalf("Redis连接失败，%v",err)
	}
	log.Println("Redis连接成功")
}
