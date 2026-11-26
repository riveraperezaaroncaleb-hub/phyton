package db

import (
	"context"
	"database/sql"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const esquema = `
CREATE TABLE IF NOT EXISTS gastos (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	descripcion TEXT NOT NULL,
	monto NUMERIC(12, 2) NOT NULL CHECK (monto >= 0),
	categoria TEXT NOT NULL,
	fecha TEXT NOT NULL,
	actualizado_en TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_gastos_fecha ON gastos(fecha DESC, id DESC);
`

var ejemplo = []struct {
	descripcion string
	monto       float64
	categoria   string
}{
	{"Compra en la pulpería", 12500, "Alimentación"},
	{"Micro de ida al centro", 3200, "Transporte"},
	{"Arriendo de la pieza", 180000, "Vivienda"},
	{"Entrada al cine", 9500, "Ocio"},
	{"Farmacia", 7400, "Salud"},
}

func Open(ruta string) (*sql.DB, error) {
	database, err := sql.Open("sqlite", ruta)
	if err != nil {
		return nil, err
	}
	database.SetMaxOpenConns(1)
	if err := database.Ping(); err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}

func Migrate(ctx context.Context, database *sql.DB) error {
	for _, sentencia := range strings.Split(esquema, ";") {
		if strings.TrimSpace(sentencia) == "" {
			continue
		}
		if _, err := database.ExecContext(ctx, sentencia); err != nil {
			return err
		}
	}
	return nil
}

func Seed(ctx context.Context, database *sql.DB) error {
	var total int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM gastos").Scan(&total); err != nil {
		return err
	}
	if total > 0 {
		return nil
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	consulta := "INSERT INTO gastos (descripcion, monto, categoria, fecha, actualizado_en) VALUES (?, ?, ?, ?, ?)"
	hoy := time.Now().UTC().Truncate(24 * time.Hour)
	ahora := time.Now().UTC().Format(time.RFC3339)
	for i, gasto := range ejemplo {
		fecha := hoy.AddDate(0, 0, -i).Format("2006-01-02")
		if _, err := tx.ExecContext(ctx, consulta, gasto.descripcion, gasto.monto, gasto.categoria, fecha, ahora); err != nil {
			return err
		}
	}
	return tx.Commit()
}
