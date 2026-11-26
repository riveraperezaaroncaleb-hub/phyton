package validation

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"controldegastos/internal/models"
)

var categorias = map[string]bool{
	"Alimentación": true,
	"Transporte":   true,
	"Vivienda":     true,
	"Ocio":         true,
	"Salud":        true,
	"Otros":        true,
}

func EsCategoriaValida(categoria string) bool {
	return categorias[categoria]
}

func ValidarGasto(cuerpo []byte) (models.Gasto, map[string]string) {
	errores := map[string]string{}
	var entrada struct {
		Descripcion any `json:"descripcion"`
		Monto       any `json:"monto"`
		Categoria   any `json:"categoria"`
		Fecha       any `json:"fecha"`
	}
	if err := json.Unmarshal(cuerpo, &entrada); err != nil {
		errores["body"] = "Se esperaba un objeto JSON válido."
		return models.Gasto{}, errores
	}

	descripcion, mensaje := validarDescripcion(entrada.Descripcion)
	if mensaje != "" {
		errores["descripcion"] = mensaje
	}

	monto, mensaje := validarMonto(entrada.Monto)
	if mensaje != "" {
		errores["monto"] = mensaje
	}

	categoria, mensaje := validarCategoria(entrada.Categoria)
	if mensaje != "" {
		errores["categoria"] = mensaje
	}

	fecha, mensaje := validarFecha(entrada.Fecha)
	if mensaje != "" {
		errores["fecha"] = mensaje
	}

	if len(errores) > 0 {
		return models.Gasto{}, errores
	}

	return models.Gasto{
		Descripcion: descripcion,
		Monto:       monto,
		Categoria:   categoria,
		Fecha:       fecha,
	}, nil
}

func validarDescripcion(valor any) (string, string) {
	texto, ok := valor.(string)
	if !ok {
		return "", "La descripción debe ser texto."
	}
	texto = strings.Join(strings.Fields(texto), " ")
	longitud := len([]rune(texto))
	if longitud < 3 || longitud > 80 {
		return "", "La descripción debe tener entre 3 y 80 caracteres."
	}
	return texto, ""
}

func validarMonto(valor any) (float64, string) {
	var monto float64
	switch dato := valor.(type) {
	case float64:
		monto = dato
	case string:
		convertido, err := strconv.ParseFloat(strings.TrimSpace(dato), 64)
		if err != nil {
			return 0, "El monto debe ser un número."
		}
		monto = convertido
	default:
		return 0, "El monto debe ser un número."
	}
	if math.IsNaN(monto) || math.IsInf(monto, 0) {
		return 0, "El monto debe ser un número finito."
	}
	if monto <= 0 || monto > 1_000_000_000 {
		return 0, "El monto debe estar entre 0,01 y 1.000.000.000."
	}
	redondeado := math.Round(monto*100) / 100
	if math.Abs(monto-redondeado) > 1e-9 {
		return 0, "El monto admite máximo dos decimales."
	}
	return redondeado, ""
}

func validarCategoria(valor any) (string, string) {
	texto, ok := valor.(string)
	if !ok {
		return "", "Selecciona una categoría válida."
	}
	texto = strings.TrimSpace(texto)
	if !categorias[texto] {
		return "", "Selecciona una categoría válida."
	}
	return texto, ""
}

func validarFecha(valor any) (string, string) {
	texto, ok := valor.(string)
	if !ok {
		return "", "La fecha debe tener el formato AAAA-MM-DD."
	}
	fecha, err := time.Parse("2006-01-02", strings.TrimSpace(texto))
	if err != nil {
		return "", "La fecha debe tener el formato AAAA-MM-DD."
	}
	if fecha.After(time.Now().UTC().Truncate(24 * time.Hour)) {
		return "", "La fecha no puede ser futura."
	}
	return fecha.Format("2006-01-02"), ""
}
