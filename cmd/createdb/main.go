package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "createdb config.json")
		os.Exit(2)
	}
	body, err := os.ReadFile(os.Args[1])
	if err != nil {
		fail(err)
	}
	var cfg struct {
		DatabaseURL string `json:"database_url"`
	}
	if err := json.Unmarshal(body, &cfg); err != nil || cfg.DatabaseURL == "" {
		fmt.Fprintln(os.Stderr, "database_url is empty")
		os.Exit(1)
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, cfg.DatabaseURL)
	if err == nil {
		conn.Close(ctx)
		fmt.Println("database ready")
		return
	}
	admin := strings.Replace(cfg.DatabaseURL, "/q05?", "/postgres?", 1)
	if admin == cfg.DatabaseURL {
		fmt.Fprintln(os.Stderr, "database is missing and the url has no /q05 name")
		os.Exit(1)
	}
	conn, err = pgx.Connect(ctx, admin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "admin connection failed")
		os.Exit(1)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "CREATE DATABASE q05"); err != nil {
		fmt.Fprintln(os.Stderr, "create database failed")
		os.Exit(1)
	}
	fmt.Println("database created")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err.Error())
	os.Exit(1)
}
