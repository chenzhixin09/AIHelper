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

func GetMySQL() (*sql.DB, error) {
	mysqlOnce.Do(func() {
		cfg := config.LoadAuthConfig()
		mysqlDB, mysqlErr = sql.Open("mysql", cfg.MySQLDSN)
		if mysqlErr != nil {
			return
		}
		mysqlErr = mysqlDB.Ping()
	})

	return mysqlDB, mysqlErr
}

func GetGORM() (*gorm.DB, error) {
	gormOnce.Do(func() {
		cfg := config.LoadAuthConfig()
		gormDB, gormErr = gorm.Open(mysql.Open(cfg.MySQLDSN), &gorm.Config{})
	})
	return gormDB, gormErr
}
