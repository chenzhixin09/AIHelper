package storage

import (
	"AIHelper/config"
	"database/sql"
	"sync"

	_ "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var (
	mysqlDB   *sql.DB
	mysqlOnce sync.Once
	mysqlErr  error

	gormDB   *gorm.DB
	gormOnce sync.Once
	gormErr  error
)

func GetMySQL(cfg config.AuthConfig) (*sql.DB, error) {
	mysqlOnce.Do(func() {
		mysqlDB, mysqlErr = sql.Open("mysql", cfg.MySQLDSN)
		if mysqlErr != nil {
			return
		}
		mysqlErr = mysqlDB.Ping()
	})

	return mysqlDB, mysqlErr
}

func GetGORM(cfg config.AuthConfig) (*gorm.DB, error) {
	gormOnce.Do(func() {
		gormDB, gormErr = gorm.Open(mysql.Open(cfg.MySQLDSN), &gorm.Config{})
	})
	return gormDB, gormErr
}
