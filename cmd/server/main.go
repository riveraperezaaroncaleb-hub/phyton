package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"controldegastos/internal/config"
	"controldegastos/internal/db"
	"controldegastos/internal/handlers"
	"controldegastos/internal/server"
)

func main() {
	cfg := config.Load()

	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("No se pudo abrir la base de datos: %v", err)
	}
	defer database.Close()

	ctx := context.Background()
	if err := db.Migrate(ctx, database); err != nil {
		log.Fatalf("No se pudo inicializar la base de datos: %v", err)
	}
	if cfg.SeedDemo {
		if err := db.Seed(ctx, database); err != nil {
			log.Printf("No se pudieron insertar los datos de ejemplo: %v", err)
		}
	}

	router, err := server.Nuevo(cfg, handlers.New(database))
	if err != nil {
		log.Fatalf("No se pudo configurar el servidor: %v", err)
	}

	servidor := &http.Server{
		Addr:              cfg.Host + ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Servidor escuchando en http://%s", servidor.Addr)
	if err := servidor.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
