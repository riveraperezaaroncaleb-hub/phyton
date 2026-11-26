package models

type Gasto struct {
	ID            int64   `json:"id"`
	Descripcion   string  `json:"descripcion"`
	Monto         float64 `json:"monto"`
	Categoria     string  `json:"categoria"`
	Fecha         string  `json:"fecha"`
	ActualizadoEn string  `json:"actualizado_en"`
}
