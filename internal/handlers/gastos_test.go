package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"controldegastos/internal/config"
	"controldegastos/internal/db"
	"controldegastos/internal/handlers"
	"controldegastos/internal/server"
)

var gastoValido = map[string]any{
	"descripcion": "Almuerzo de prueba",
	"monto":       12500.50,
	"categoria":   "Alimentación",
	"fecha":       time.Now().UTC().Format("2006-01-02"),
}

func nuevoRouter(t *testing.T) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatal(err)
	}
	router, err := server.Nuevo(config.Config{Debug: true, MaxBodyBytes: 1 << 20}, handlers.New(database))
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func hacer(router http.Handler, metodo, ruta string, cuerpo any) *httptest.ResponseRecorder {
	var lector *bytes.Reader
	if cuerpo != nil {
	serializado, err := json.Marshal(cuerpo)
		if err != nil {
			panic(err)
		}
		lector = bytes.NewReader(serializado)
	} else {
		lector = bytes.NewReader(nil)
	}
	peticion := httptest.NewRequest(metodo, ruta, lector)
	peticion.Header.Set("Content-Type", "application/json")
	respuesta := httptest.NewRecorder()
	router.ServeHTTP(respuesta, peticion)
	return respuesta
}

func TestSaludYListadoVacio(t *testing.T) {
	router := nuevoRouter(t)
	if respuesta := hacer(router, http.MethodGet, "/api/health", nil); respuesta.Code != http.StatusOK {
		t.Fatalf("health: se esperaba 200, se obtuvo %d", respuesta.Code)
	}
	respuesta := hacer(router, http.MethodGet, "/api/gastos", nil)
	if respuesta.Code != http.StatusOK || respuesta.Body.String() != `{"gastos":[]}` {
		t.Fatalf("listado: %d %s", respuesta.Code, respuesta.Body.String())
	}
}

func TestCrearValidarBuscarActualizarYEliminar(t *testing.T) {
	router := nuevoRouter(t)

	respuesta := hacer(router, http.MethodPost, "/api/gastos", gastoValido)
	if respuesta.Code != http.StatusCreated {
		t.Fatalf("crear: se esperaba 201, se obtuvo %d %s", respuesta.Code, respuesta.Body.String())
	}
	if respuesta.Header().Get("Location") != "/api/gastos/1" {
		t.Fatalf("Location incorrecto: %s", respuesta.Header().Get("Location"))
	}

	invalido := map[string]any{"descripcion": "a", "monto": -1, "categoria": "X", "fecha": "2030-01-01"}
	respuesta = hacer(router, http.MethodPost, "/api/gastos", invalido)
	if respuesta.Code != http.StatusBadRequest {
		t.Fatalf("validación: se esperaba 400, se obtuvo %d", respuesta.Code)
	}
	var errorBody map[string]any
	if err := json.Unmarshal(respuesta.Body.Bytes(), &errorBody); err != nil {
		t.Fatal(err)
	}
	campos, ok := errorBody["campos"].(map[string]any)
	if !ok || len(campos) != 4 {
		t.Fatalf("campos incorrectos: %v", errorBody)
	}

	otro := map[string]any{"descripcion": "Micro", "monto": 3200, "categoria": "Transporte", "fecha": gastoValido["fecha"]}
	hacer(router, http.MethodPost, "/api/gastos", otro)

	if respuesta := hacer(router, http.MethodGet, "/api/gastos?q=micro", nil); !bytes.Contains(respuesta.Body.Bytes(), []byte("Micro")) {
		t.Fatalf("búsqueda fallida: %s", respuesta.Body.String())
	}
	if respuesta := hacer(router, http.MethodGet, "/api/gastos?categoria=Transporte", nil); !bytes.Contains(respuesta.Body.Bytes(), []byte("Micro")) {
		t.Fatalf("filtro fallido: %s", respuesta.Body.String())
	}
	if respuesta := hacer(router, http.MethodGet, "/api/gastos?categoria=Invalida", nil); respuesta.Code != http.StatusBadRequest {
		t.Fatalf("categoría inválida: %d", respuesta.Code)
	}

	cambiado := map[string]any{"descripcion": "Cena actualizada", "monto": 20000, "categoria": "Ocio", "fecha": gastoValido["fecha"]}
	respuesta = hacer(router, http.MethodPut, "/api/gastos/1", cambiado)
	if respuesta.Code != http.StatusOK || !bytes.Contains(respuesta.Body.Bytes(), []byte("Cena actualizada")) {
		t.Fatalf("editar: %d %s", respuesta.Code, respuesta.Body.String())
	}

	if respuesta := hacer(router, http.MethodDelete, "/api/gastos/1", nil); respuesta.Code != http.StatusOK {
		t.Fatalf("eliminar: %d", respuesta.Code)
	}
	if respuesta := hacer(router, http.MethodGet, "/api/gastos/1", nil); respuesta.Code != http.StatusNotFound {
		t.Fatalf("404 tras eliminar: %d", respuesta.Code)
	}
	if respuesta := hacer(router, http.MethodDelete, "/api/gastos/1", nil); respuesta.Code != http.StatusNotFound {
		t.Fatalf("404 al eliminar dos veces: %d", respuesta.Code)
	}
}

func TestPersistencia(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "persistente.db")
	database, err := db.Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatal(err)
	}
	router, err := server.Nuevo(config.Config{Debug: true, MaxBodyBytes: 1 << 20}, handlers.New(database))
	if err != nil {
		t.Fatal(err)
	}
	if respuesta := hacer(router, http.MethodPost, "/api/gastos", gastoValido); respuesta.Code != http.StatusCreated {
		t.Fatalf("crear: %d", respuesta.Code)
	}
	database.Close()

	segundo, err := db.Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer segundo.Close()
	var total int
	if err := segundo.QueryRow("SELECT COUNT(*) FROM gastos").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Fatalf("se esperaba 1 registro persistido, se obtuvo %d", total)
	}
}
