package server

import (
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"controldegastos/internal/config"
	"controldegastos/internal/handlers"
	"controldegastos/web"
)

func Nuevo(cfg config.Config, handler *handlers.Handler) (*gin.Engine, error) {
	if !cfg.Debug {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.CustomRecovery(func(c *gin.Context, _ any) {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error": "Error interno del servidor. Inténtalo de nuevo.",
		})
	}))
	router.Use(limitarCuerpo(cfg.MaxBodyBytes))
	if len(cfg.AllowedHosts) > 0 {
		router.Use(verificarHost(cfg.AllowedHosts))
	}

	plantillas, err := template.ParseFS(web.Files, "templates/*.html")
	if err != nil {
		return nil, err
	}
	router.SetHTMLTemplate(plantillas)

	estaticos, err := fs.Sub(web.Files, "static")
	if err != nil {
		return nil, err
	}
	router.StaticFS("/static", http.FS(estaticos))

	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recurso no encontrado."})
	})
	router.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": "Método no permitido."})
	})

	handler.Register(router)
	router.GET("/", func(c *gin.Context) {
		c.HTML(http.StatusOK, "index.html", nil)
	})
	return router, nil
}

func limitarCuerpo(maximo int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maximo)
		}
		c.Next()
	}
}

func verificarHost(permitidos []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		host := c.Request.Host
		if conocido, _, err := net.SplitHostPort(host); err == nil {
			host = conocido
		}
		host = strings.ToLower(strings.Trim(host, "[]"))
		for _, permitido := range permitidos {
			if permitido == host {
				c.Next()
				return
			}
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Host no permitido."})
	}
}
