package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func pageInt(c *gin.Context, name string, fallback, min, max int) (int, bool) {
	raw := c.Query(name)
	if raw == "" {
		return fallback, true
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < min || value > max {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数校验失败"})
		return 0, false
	}
	return value, true
}
