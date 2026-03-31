package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"shortener/internal/config"
	"shortener/internal/handler"
	"shortener/internal/repository"
	"shortener/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()

	db := mustConnectPostgres(ctx, cfg.DatabaseURL)
	defer db.Close()

	rdb := mustConnectRedis(ctx, cfg.RedisAddr)
	defer rdb.Close()

	pg := repository.NewLinkRepo(db)
	cache := repository.NewCacheRepo(rdb)

	svc := service.New(pg, cache, cfg.BaseURL, cfg.DefaultTTLHours)
	svc.StartExpiryWorker(ctx)

	h := handler.NewHandler(svc)
	router := handler.NewRouter(h)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: router,
	}

	go func() {
		log.Printf("[server] listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("[server] shutting down")
	shutCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

func mustConnectPostgres(ctx context.Context, url string) *pgxpool.Pool {
	for i := 1; i <= 10; i++ {
		db, err := pgxpool.New(ctx, url)
		if err == nil {
			if pingErr := db.Ping(ctx); pingErr == nil {
				log.Println("[server] connected to postgres")
				return db
			}
			db.Close()
		}
		log.Printf("[server] waiting for postgres (%d/10)...", i)
		time.Sleep(3 * time.Second)
	}
	log.Fatal("[server] could not connect to postgres")
	return nil
}

func mustConnectRedis(ctx context.Context, addr string) *redis.Client {
	for i := 1; i <= 10; i++ {
		rdb := redis.NewClient(&redis.Options{Addr: addr})
		if err := rdb.Ping(ctx).Err(); err == nil {
			log.Println("[server] connected to redis")
			return rdb
		} else {
			_ = rdb.Close()
		}
		log.Printf("[server] waiting for redis (%d/10)...", i)
		time.Sleep(3 * time.Second)
	}
	log.Fatal("[server] could not connect to redis")
	return nil
}
