package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
	"traceplan/api/internal/platform/database"

	"github.com/gin-gonic/gin"
)

func main() {
	dsh := os.Getenv("DATABASE_URL")
	if dsh == "" {
		fmt.Println("请配置数据库")
		return
	}

	db, err := database.NewPostgres(context.Background(), dsh)
	if err != nil {
		log.Fatalf("connect db failed: %v", err)
	}

	router := gin.Default()
	router.GET("/health", func(c *gin.Context) {
		var count int64
		if err := db.WithContext(c.Request.Context()).Table("app.projects").Count(&count).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "projects": count})
	})

	s := &http.Server{
		Addr:           ":8080",
		Handler:        router,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	s.ListenAndServe()
}
