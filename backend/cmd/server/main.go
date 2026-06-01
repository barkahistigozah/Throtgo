package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"throtgo/backend/internal/api"
	"throtgo/backend/internal/throttle"
)

func main() {
	logger := log.New(os.Stdout, "[throtgo] ", log.LstdFlags)
	manager := throttle.NewManager()

	port := os.Getenv("THROTGO_PORT")
	if port == "" {
		port = "8787"
	}

	handler := api.NewServer(manager, logger)
	if staticDir := frontendDist(); staticDir != "" {
		handler = withFrontend(handler, staticDir)
		logger.Printf("serving frontend from %s", staticDir)
	}

	server := &http.Server{
		Addr:              "127.0.0.1:" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Printf("API listening on http://%s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("server failed: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	logger.Println("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := manager.Stop(ctx); err != nil && !errors.Is(err, throttle.ErrNoSession) {
		logger.Printf("cleanup warning: %v", err)
	}
	if err := server.Shutdown(ctx); err != nil {
		logger.Printf("server shutdown warning: %v", err)
	}
}

func frontendDist() string {
	if explicit := os.Getenv("THROTGO_WEB_DIR"); explicit != "" {
		if info, err := os.Stat(explicit); err == nil && info.IsDir() {
			return explicit
		}
	}

	candidates := []string{
		filepath.Join("frontend", "dist"),
		filepath.Join("..", "frontend", "dist"),
		filepath.Join("..", "..", "frontend", "dist"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

func withFrontend(apiHandler http.Handler, staticDir string) http.Handler {
	static := http.FileServer(http.Dir(staticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.Path) >= 5 && r.URL.Path[:5] == "/api/" {
			apiHandler.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/" {
			static.ServeHTTP(w, r)
			return
		}
		path := filepath.Join(staticDir, filepath.Clean(r.URL.Path))
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			static.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(staticDir, "index.html"))
	})
}
