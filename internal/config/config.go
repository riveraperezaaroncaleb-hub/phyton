package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Host         string
	Port         string
	DatabasePath string
	Debug        bool
	MaxBodyBytes int64
	AllowedHosts []string
	SeedDemo     bool
}

func Load() Config {
	_ = godotenv.Load()

	ruta := Get("DATABASE_PATH", "data/gastos.db")
	if !filepath.IsAbs(ruta) {
		if raiz, err := os.Getwd(); err == nil {
			ruta = filepath.Join(raiz, ruta)
		}
	}

	mb, err := strconv.ParseInt(Get("MAX_BODY_MB", "1"), 10, 64)
	if err != nil || mb < 1 {
		mb = 1
	}
	debug, _ := strconv.ParseBool(Get("GIN_DEBUG", "false"))
	semilla, _ := strconv.ParseBool(Get("SEED_DEMO", "false"))

	hosts := []string{}
	for _, host := range strings.Split(Get("ALLOWED_HOSTS", ""), ",") {
		host = strings.ToLower(strings.TrimSpace(host))
		if host != "" {
			hosts = append(hosts, host)
		}
	}

	return Config{
		Host:         Get("HOST", "0.0.0.0"),
		Port:         Get("PORT", "5000"),
		DatabasePath: ruta,
		Debug:        debug,
		MaxBodyBytes: mb * 1024 * 1024,
		AllowedHosts: hosts,
		SeedDemo:     semilla,
	}
}

func Get(clave, defecto string) string {
	if valor := strings.TrimSpace(os.Getenv(clave)); valor != "" {
		return valor
	}
	return defecto
}
