package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"az-tun/internal/server"
)

func main() {
	controlAddr := flag.String("control", ":7000", "control listener address")
	publicAddr := flag.String("public", ":9000", "public listener address")
	token := flag.String("token", "", "shared auth token")
	flag.Parse()

	logger := log.New(os.Stdout, "tun-server ", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := server.New(server.Config{
		ControlAddr:       *controlAddr,
		PublicAddr:        *publicAddr,
		Token:             *token,
		Logger:            logger,
		StreamOpenTimeout: 5 * time.Second,
	})

	logger.Printf("starting control listener on %s", *controlAddr)
	logger.Printf("starting public listener on %s", *publicAddr)

	if err := srv.Serve(ctx); err != nil && err != context.Canceled {
		logger.Fatal(err)
	}
}
