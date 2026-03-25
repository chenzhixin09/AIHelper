package storage

import (
	"AIHelper/config"
	"database/sql"
	"sync"

	_ "github.com/go-sql-driver/mysql"
)

var (
	mysqlDB   *sql.DB
	mysqlOnce sync.Once
	mysqlErr  error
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
