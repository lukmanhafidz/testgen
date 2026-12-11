package testhelper

import (
	"log"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func MockDBConn(db *gorm.DB, isCommit, isRollback bool) (*gorm.DB, sqlmock.Sqlmock) {
	if db != nil {
		return db, nil
	}

	sqlDb, mockCfg, err := sqlmock.New()
	if err != nil {
		log.Fatal("an error '%s' was not expected when opening a stub database connection", err)
	}

	if isCommit {
		mockCfg.ExpectBegin()
		mockCfg.ExpectCommit()
	} else if isRollback {
		mockCfg.ExpectBegin()
		mockCfg.ExpectRollback()
	}

	dialector := postgres.New(postgres.Config{
		DSN:                  "sqlmock_db_0",
		DriverName:           "postgres",
		Conn:                 sqlDb,
		PreferSimpleProtocol: true,
	})

	gormDb, err := gorm.Open(dialector)
	if err != nil {
		log.Fatal("connection error")
		return nil, nil
	}

	return gormDb, mockCfg
}
