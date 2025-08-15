package db

import (
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"log"
	"os"
	"strings"
)

type DB struct {
	*sqlx.DB
}

var Database *DB

func InitPostgres() {
	//test conn
	err := godotenv.Load()
	if err != nil {
		log.Fatalf("err loading: %v", err)
	}
	host := os.Getenv("DB_ENDPOINT")
	port := 5432
	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")
	dbname := os.Getenv("DB_NAME")
	psqlInfo := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s", host, port, user, password, dbname)
	db, errDB := sqlx.Open("postgres", psqlInfo)
	if errDB != nil {
		log.Fatal(errDB)
		return
	}
	Database = &DB{db}
	_, err = InsertSQL("UPDATE nodes SET available = false, busy = false WHERE id <> 0")
	if err != nil {
		log.Fatalf("[Director] Failed to set node available = false: %v", err)
	}
}
func ReadSql(SQL string, params ...interface{}) (*sqlx.Rows, error) {
	results, errRow := Database.Queryx(SQL, params...)
	if errRow != nil {
		fmt.Println(errRow.Error())
		return nil, errRow
	} else {
		return results, nil
	}
}

func ReadValue[T any](SQL string, params ...interface{}) (T, error) {
	d := make(chan T, 1)
	e := make(chan error, 1)
	go func(data chan T, err chan error) {
		var an T
		errDB := Database.QueryRow(SQL, params...).Scan(&an)
		if errDB != nil {
			err <- errDB
		} else {
			data <- an
		}
	}(d, e)
	select {
	case data := <-d:
		close(d)
		close(e)
		return data, nil
	case err := <-e:
		close(d)
		close(e)
		return getZero[T](), err
	}
}

func ReadValueEmpty[T any](SQL string, params ...interface{}) T {
	d := make(chan T, 1)
	e := make(chan error, 1)
	go func(data chan T, err chan error) {
		var an T
		errDB := Database.QueryRow(SQL, params...).Scan(&an)
		if errDB != nil {
			err <- errDB
		} else {
			data <- an
		}
	}(d, e)
	select {
	case data := <-d:
		close(d)
		close(e)
		return data
	case err := <-e:
		close(d)
		close(e)
		log.Println(err)
		return getZero[T]()
	}
}

func ReadStruct[T any](SQL string, params ...interface{}) (T, error) {
	d := make(chan T, 1)
	e := make(chan error, 1)
	go func(data chan T, err chan error) {
		rows, errDB := Database.Queryx(SQL, params...)
		if errDB != nil {
			fmt.Println("Error: " + errDB.Error())
			_ = rows.Close()
			err <- errDB
		} else {
			var s T
			s, errDB := ParseStruct[T](rows)
			if errDB != nil {
				fmt.Println("Error: " + errDB.Error())
				_ = rows.Close()
				err <- errDB
			}
			_ = rows.Close()
			data <- s
		}
	}(d, e)
	select {
	case data := <-d:
		close(d)
		close(e)
		return data, nil
	case err := <-e:
		fmt.Println("Error: " + err.Error())
		close(d)
		close(e)
		return getZero[T](), err
	}
}

func ReadStructEmpty[T any](SQL string, params ...interface{}) T {
	d := make(chan T, 1)
	go func(data chan T) {
		rows, err := Database.Queryx(SQL, params...)
		if err != nil {
			fmt.Println(err.Error())
			i := getZero[T]()
			_ = rows.Close()
			data <- i
			//return i
		} else {
			var s T
			s, err := ParseStruct[T](rows)
			if err != nil {
				fmt.Println(err.Error())
				_ = rows.Close()
				data <- getZero[T]()
				//return getZero[T]()
			}
			_ = rows.Close()
			data <- s
		}
	}(d)
	select {
	case data := <-d:
		close(d)
		return data
	}
}

func ReadArrayStruct[T any](SQL string, params ...interface{}) ([]T, error) {
	d := make(chan []T, 1)
	e := make(chan error, 1)
	go func(data chan []T, err chan error) {
		rows, errDB := ReadSql(SQL, params...)
		if errDB != nil {
			err <- errDB
		} else {
			s := ParseArrayStruct[T](rows)
			if errDB != nil {
				_ = rows.Close()
				err <- errDB
			}
			_ = rows.Close()
			data <- s
		}
	}(d, e)
	select {
	case data := <-d:
		close(d)
		close(e)
		return data, nil
	case err := <-e:
		close(d)
		close(e)
		return getZeroArray[T](), err
	}
}

func ReadArray[T any](SQL string, params ...interface{}) ([]T, error) {
	d := make(chan []T, 1)
	e := make(chan error, 1)
	go func(data chan []T, err chan error) {
		i := make([]T, 0)
		rows, errDB := Database.Queryx(SQL, params...)
		if errDB != nil {
			fmt.Println(errDB.Error())
			//data <- i
			err <- errDB
			return
		} else {
			for rows.Next() {
				var s T
				if errDB := rows.Scan(&s); errDB != nil {
					//data <- i
					err <- errDB
					return
				} else {
					i = append(i, s)
				}
			}
			_ = rows.Close()
			data <- i
			return
		}
	}(d, e)
	select {
	case data := <-d:
		close(d)
		close(e)
		return data, nil
	case err := <-e:
		close(d)
		close(e)
		return getZeroArray[T](), err
	}
}

func ParseArrayStruct[T any](rows *sqlx.Rows) []T {
	d := make(chan []T, 1)
	e := make(chan error, 1)
	go func(data chan []T, errChan chan error) {
		var stk T
		stakeArray := make([]T, 0)
		count := 0
		for rows.Next() {
			count++
			if err := rows.StructScan(&stk); err != nil {
				fmt.Println(err.Error())
				errChan <- err
				//return nil
			} else {
				stakeArray = append(stakeArray, stk)
			}
		}
		_ = rows.Close()
		data <- stakeArray
		//return stakeArray
	}(d, e)
	select {
	case data := <-d:
		close(d)
		close(e)
		return data
	case _ = <-e:
		close(d)
		close(e)
		return nil
	}
}

func ParseStruct[T any](rows *sqlx.Rows) (T, error) {
	d := make(chan T, 1)
	e := make(chan error, 1)
	go func(data chan T, errChan chan error) {
		var stk T
		for rows.Next() {
			if err := rows.StructScan(&stk); err != nil {
				_ = rows.Close()
				errChan <- err
			}
		}
		_ = rows.Close()
		data <- stk
	}(d, e)
	select {
	case data := <-d:
		close(d)
		close(e)
		return data, nil
	case err := <-e:
		close(d)
		close(e)
		return getZero[T](), err
	}
}

func getZero[T any]() T {
	var result T
	return result
}

func getZeroArray[T any]() []T {
	var result []T
	return result
}

func InsertSQL(SQL string, params ...interface{}) (int64, error) {
	tx, err := Database.Begin()
	if err != nil {
		return 0, err
	}

	var insertedID int64

	// If it's an INSERT statement with RETURNING id
	if strings.Contains(strings.ToLower(SQL), "insert") && strings.Contains(strings.ToLower(SQL), "returning") {
		err = tx.QueryRow(SQL, params...).Scan(&insertedID)
		if err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				return 0, fmt.Errorf("rollback error: %v (original error: %v)", rollbackErr, err)
			}
			return 0, err
		}
	} else {
		// For other statements
		if _, err = tx.Exec(SQL, params...); err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				return 0, fmt.Errorf("rollback error: %v (original error: %v)", rollbackErr, err)
			}
			return 0, err
		}
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return insertedID, nil
}
