package handlers

import (
	"database/sql"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"controldegastos/internal/models"
	"controldegastos/internal/validation"
)

type Handler struct {
	DB *sql.DB
}

func New(db *sql.DB) *Handler {
	return &Handler{DB: db}
}

func (h *Handler) Register(router *gin.Engine) {
	api := router.Group("/api")
	api.GET("/health", h.Health)
	api.GET("/gastos", h.Listar)
	api.GET("/gastos/:id", h.Obtener)
	api.POST("/gastos", h.Crear)
	api.PUT("/gastos/:id", h.Actualizar)
	api.DELETE("/gastos/:id", h.Eliminar)
}

func responderError(c *gin.Context, estado int, mensaje string, campos map[string]string) {
	respuesta := gin.H{"error": mensaje}
	if campos != nil {
		respuesta["campos"] = campos
	}
	c.JSON(estado, respuesta)
}

func responderFallo(c *gin.Context, err error) {
	log.Printf("error interno: %v", err)
	responderError(c, http.StatusInternalServerError, "Error interno del servidor. Inténtalo de nuevo.", nil)
}

func identificador(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		responderError(c, http.StatusBadRequest, "Identificador no válido.", nil)
		return 0, false
	}
	return id, true
}

func (h *Handler) leerGasto(c *gin.Context) (models.Gasto, map[string]string, int) {
	cuerpo, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if strings.Contains(err.Error(), "request body too large") {
			return models.Gasto{}, nil, http.StatusRequestEntityTooLarge
		}
		return models.Gasto{}, nil, http.StatusBadRequest
	}
	gasto, campos := validation.ValidarGasto(cuerpo)
	if len(campos) > 0 {
		return models.Gasto{}, campos, http.StatusBadRequest
	}
	return gasto, nil, 0
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) Listar(c *gin.Context) {
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	categoria := strings.TrimSpace(c.Query("categoria"))
	if categoria != "" && !validation.EsCategoriaValida(categoria) {
		responderError(c, http.StatusBadRequest, "Categoría no reconocida.", map[string]string{
			"categoria": "Categoría no reconocida.",
		})
		return
	}

	consulta := "SELECT id, descripcion, monto, categoria, fecha, actualizado_en FROM gastos"
	clausulas := []string{}
	argumentos := []any{}
	if q != "" {
		clausulas = append(clausulas, "(LOWER(descripcion) LIKE ? OR LOWER(categoria) LIKE ?)")
		comodin := "%" + q + "%"
		argumentos = append(argumentos, comodin, comodin)
	}
	if categoria != "" {
		clausulas = append(clausulas, "categoria = ?")
		argumentos = append(argumentos, categoria)
	}
	if len(clausulas) > 0 {
		consulta += " WHERE " + strings.Join(clausulas, " AND ")
	}
	consulta += " ORDER BY fecha DESC, id DESC"

	filas, err := h.DB.QueryContext(c.Request.Context(), consulta, argumentos...)
	if err != nil {
		responderFallo(c, err)
		return
	}
	defer filas.Close()

	gastos := []models.Gasto{}
	for filas.Next() {
		var gasto models.Gasto
		if err := filas.Scan(&gasto.ID, &gasto.Descripcion, &gasto.Monto, &gasto.Categoria, &gasto.Fecha, &gasto.ActualizadoEn); err != nil {
			responderFallo(c, err)
			return
		}
		gastos = append(gastos, gasto)
	}
	c.JSON(http.StatusOK, gin.H{"gastos": gastos})
}

func (h *Handler) Obtener(c *gin.Context) {
	id, ok := identificador(c)
	if !ok {
		return
	}
	gasto, err := h.buscar(c, id)
	if err != nil {
		responderFallo(c, err)
		return
	}
	if gasto == nil {
		responderError(c, http.StatusNotFound, "No se encontró el gasto solicitado.", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"gasto": gasto})
}

func (h *Handler) Crear(c *gin.Context) {
	gasto, campos, estado := h.leerGasto(c)
	if campos != nil {
		responderError(c, http.StatusBadRequest, "Revisa los campos del formulario.", campos)
		return
	}
	if estado != 0 {
		responderError(c, estado, "El cuerpo de la solicitud es demasiado grande.", nil)
		return
	}

	resultado, err := h.DB.ExecContext(
		c.Request.Context(),
		"INSERT INTO gastos (descripcion, monto, categoria, fecha, actualizado_en) VALUES (?, ?, ?, ?, datetime('now'))",
		gasto.Descripcion, gasto.Monto, gasto.Categoria, gasto.Fecha,
	)
	if err != nil {
		responderFallo(c, err)
		return
	}
	id, err := resultado.LastInsertId()
	if err != nil {
		responderFallo(c, err)
		return
	}
	creado, err := h.buscar(c, id)
	if err != nil {
		responderFallo(c, err)
		return
	}
	c.Header("Location", "/api/gastos/"+strconv.FormatInt(id, 10))
	c.JSON(http.StatusCreated, gin.H{"gasto": creado})
}

func (h *Handler) Actualizar(c *gin.Context) {
	id, ok := identificador(c)
	if !ok {
		return
	}
	gasto, campos, estado := h.leerGasto(c)
	if campos != nil {
		responderError(c, http.StatusBadRequest, "Revisa los campos del formulario.", campos)
		return
	}
	if estado != 0 {
		responderError(c, estado, "El cuerpo de la solicitud es demasiado grande.", nil)
		return
	}

	resultado, err := h.DB.ExecContext(
		c.Request.Context(),
		"UPDATE gastos SET descripcion = ?, monto = ?, categoria = ?, fecha = ?, actualizado_en = datetime('now') WHERE id = ?",
		gasto.Descripcion, gasto.Monto, gasto.Categoria, gasto.Fecha, id,
	)
	if err != nil {
		responderFallo(c, err)
		return
	}
	filas, err := resultado.RowsAffected()
	if err != nil {
		responderFallo(c, err)
		return
	}
	if filas == 0 {
		responderError(c, http.StatusNotFound, "No se encontró el gasto solicitado.", nil)
		return
	}
	actualizado, err := h.buscar(c, id)
	if err != nil {
		responderFallo(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"gasto": actualizado})
}

func (h *Handler) Eliminar(c *gin.Context) {
	id, ok := identificador(c)
	if !ok {
		return
	}
	resultado, err := h.DB.ExecContext(c.Request.Context(), "DELETE FROM gastos WHERE id = ?", id)
	if err != nil {
		responderFallo(c, err)
		return
	}
	filas, err := resultado.RowsAffected()
	if err != nil {
		responderFallo(c, err)
		return
	}
	if filas == 0 {
		responderError(c, http.StatusNotFound, "No se encontró el gasto solicitado.", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) buscar(c *gin.Context, id int64) (*models.Gasto, error) {
	var gasto models.Gasto
	err := h.DB.QueryRowContext(
		c.Request.Context(),
		"SELECT id, descripcion, monto, categoria, fecha, actualizado_en FROM gastos WHERE id = ?",
		id,
	).Scan(&gasto.ID, &gasto.Descripcion, &gasto.Monto, &gasto.Categoria, &gasto.Fecha, &gasto.ActualizadoEn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &gasto, nil
}
