package config

import (
	"errors"
	"fmt"
	"github.com/goccy/go-json"
	"log"
	"os"
)

type Config struct {
	NodeName string `json:"node_name"`
	Wallet   string `json:"wallet"`
	LastJob  string `json:"last_job"`
}

func getFileName() string {
	model := os.Getenv("MODEL")
	if model == "" {
		model = "default"
	}
	return fmt.Sprintf("./data/config_%s.json", model)
}

func SaveConfig(cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(getFileName(), data, 0644)
}

func LoadConfig() (Config, error) {
	data, err := os.ReadFile(getFileName())
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	err = json.Unmarshal(data, &cfg)
	return cfg, err
}

func LoadField(key Key) (string, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return "", err
	}
	switch key {
	case NodeName:
		return cfg.NodeName, nil
	case Wallet:
		return cfg.Wallet, nil
	case LastJob:
		return cfg.LastJob, nil
	default:
		return "", errors.New("invalid key")
	}
}

func ModifyField(key Key, value string) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}
	switch key {
	case NodeName:
		cfg.NodeName = value
	case Wallet:
		cfg.Wallet = value
	case LastJob:
		cfg.LastJob = value
	default:
		return errors.New("invalid key")
	}
	return SaveConfig(cfg)
}

func IsConfigEmpty() bool {
	path := getFileName()
	_, err := os.Stat(path)
	if os.IsNotExist(err) {
		log.Println("Config file does not exist:", path)
		return true
	}
	cfg, err := LoadConfig()
	if err != nil {
		return true
	}
	return len(cfg.NodeName) == 0 && len(cfg.Wallet) == 0
}
