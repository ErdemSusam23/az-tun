package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"az-tun/internal/client"
)

func main() {
	serverAddr := flag.String("server", "127.0.0.1:7000", "server control address")
	localAddr := flag.String("local", "127.0.0.1:8080", "local target address")
	token := flag.String("token", "", "shared auth token")
	flag.Parse()

	logger := log.New(os.Stdout, "tun-client ", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Printf("connecting to server %s", *serverAddr)
	logger.Printf("forwarding public traffic to local target %s", *localAddr)

	c := client.New(client.Config{
		ServerAddr: *serverAddr,
		LocalAddr:  *localAddr,
		Token:      *token,
		Logger:     logger,
	})

	if err := c.Run(ctx); err != nil && err != context.Canceled {
		logger.Fatal(err)
	}
}
