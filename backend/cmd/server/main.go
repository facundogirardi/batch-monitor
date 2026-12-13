package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"batch-monitor/internal/api"
	"batch-monitor/internal/demo"
	"batch-monitor/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// DATA_FILE vacío ("-") = solo memoria (útil para la demo en Cloud Run).
	path := env("DATA_FILE", "data/batch.json")
	if path == "-" {
		path = ""
	}
	st, err := store.Open(path)
	if err != nil {
		slog.Error("no se pudo abrir el almacenamiento", "err", err)
		os.Exit(1)
	}
	if os.Getenv("DEMO") == "true" && st.Empty() {
		runs, slas := demo.Generate(time.Now().UTC(), 45)
		for _, s := range slas {
			_ = st.PutSLA(s)
		}
		if _, _, err := st.Upsert(runs); err != nil {
			slog.Error("no se pudieron cargar los datos de demo", "err", err)
			os.Exit(1)
		}
		slog.Info("datos de demo cargados", "corridas", len(runs))
	}

	srv := &api.Server{Store: st, ReadOnly: os.Getenv("READ_ONLY") == "true"}
	staticDir := env("STATIC_DIR", "../frontend/dist")
	if _, err := os.Stat(staticDir); err != nil {
		slog.Warn("no se encontró el front compilado; solo se sirve la API", "dir", staticDir)
		staticDir = ""
	}

	// Por defecto escucha solo en la máquina local: la app no tiene login.
	// En un contenedor, HOST=0.0.0.0 (lo define el Dockerfile).
	addr := env("HOST", "127.0.0.1") + ":" + env("PORT", "8080")
	httpSrv := &http.Server{Addr: addr, Handler: srv.Handler(staticDir), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		slog.Info("servidor escuchando", "addr", addr, "solo_lectura", srv.ReadOnly)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("error del servidor", "err", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdown)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
