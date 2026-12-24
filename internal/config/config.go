package config

import (
	"errors"
	"os"
)

type Config struct{ Admin, Address, Database string }

func Load() (Config, error) {
	c := Config{os.Getenv("ADMIN_TOKEN"), os.Getenv("HTTP_ADDR"), os.Getenv("DB_PATH")}
	if c.Admin == "" {
		return c, errors.New("set ADMIN_TOKEN")
	}
	if c.Address == "" {
		c.Address = ":8080"
	}
	if c.Database == "" {
		c.Database = "documents.db"
	}
	return c, nil
}
