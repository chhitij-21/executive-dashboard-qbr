package main

import (
	"bufio"
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"executive-dashboard-qbr-go/internal/api"
	"executive-dashboard-qbr-go/internal/auth"
	"executive-dashboard-qbr-go/internal/repository"
	"executive-dashboard-qbr-go/internal/rules"
)

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.Trim(val, `"'`)
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func resolveRepoRoot() string {
	if wd, err := os.Getwd(); err == nil {
		if _, err := os.Stat(filepath.Join(wd, "backend", "config", "rules.yaml")); err == nil {
			return wd
		}
		parent := filepath.Dir(wd)
		if _, err := os.Stat(filepath.Join(parent, "backend", "config", "rules.yaml")); err == nil {
			return parent
		}
	}
	return "."
}

func main() {
	rootDir := resolveRepoRoot()
	loadDotEnv(filepath.Join(rootDir, ".env"))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	rulesEngine := rules.NewEngine(filepath.Join(rootDir, "backend", "config"))
	store := repository.NewStore(rootDir)
	authSvc := auth.NewService(store)
	srvHandler := api.NewServer(rootDir, store, rulesEngine, authSvc).Router()

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           srvHandler,
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("[server-go] Executive QBR Go API Engine listening on http://localhost:%s (root=%s)\n", port, rootDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[server-go] Listen failed: %v\n", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("[server-go] Shutting down gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
