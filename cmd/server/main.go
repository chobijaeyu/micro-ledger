package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"micro-ledger/gen/ledger/v1/ledgerv1connect"
	"micro-ledger/internal/db"
	"micro-ledger/internal/interceptor"
	"micro-ledger/internal/server"
)

func main() {
	ctx := context.Background()
	dsn := "file:micro_ledger.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"

	client, err := db.Open(ctx, dsn, true)
	if err != nil {
		slog.Error("open db failed", "err", err)
		os.Exit(1)
	}
	defer client.Close()

	if err := db.SeedDemoData(ctx, client); err != nil {
		slog.Error("seed demo data failed", "err", err)
		os.Exit(1)
	}

	connectSrv := connect.NewServer(interceptor.NewLoggingAndErrorInterceptor())
	ledgerv1connect.RegisterLedgerServiceHandler(connectSrv, server.NewLedgerServer(client))

	mux := http.NewServeMux()
	connecthttp.Mount(mux, connectSrv)

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		Protocols:         protocols,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	slog.Info("Micro Ledger Connect v2 server listening on :8080 (HTTP/1.1 + h2c HTTP/2)")
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server exited", "err", err)
		os.Exit(1)
	}
}
