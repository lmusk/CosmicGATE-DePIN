package config

type Key string

const (
	NodeName Key = "node_name"
	Wallet   Key = "wallet"
	LastJob  Key = "last_job"
)

func (k Key) String() string {
	return string(k)
}
