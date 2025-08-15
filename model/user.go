package model

import "time"

type User struct {
	Id         int       `db:"id"`
	Address    *string   `db:"address"`
	DateAdded  string    `db:"date_added"`
	WalletType int       `db:"wallet_type"`
	Email      *string   `db:"email"`
	Uid        *string   `db:"uid"`
	Secret     *string   `db:"secret"`
	LastLogin  time.Time `db:"last_login"`
}
