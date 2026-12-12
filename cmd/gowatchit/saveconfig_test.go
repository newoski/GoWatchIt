package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/database"
	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/require"
)

// a refused section leaves every section unsaved
func TestSaveConfigAllOrNothing(t *testing.T) {
	db, err := database.GetDB(":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	require.NoError(t, database.RunMigrations(db))
	require.NoError(t, config.InitConfig(db))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/config", SaveConfig)

	w := call(t, r, http.MethodPost, "/api/config", `{"plex":{"enabled":true,"url":"10.0.0.9"},"ezbeq":{"enabled":true,"mediafolders":"/movies = skip"}}`)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "movies, tv or both")
	var p models.PlexConfig
	_ = config.GetConfig().LoadConfig(context.Background(), &p)
	require.NotEqual(t, "10.0.0.9", p.URL, "plex was saved although the request was refused")

	w = call(t, r, http.MethodPost, "/api/config", `{"plex":{"enabled":true,"url":"10.0.0.9"},"ezbeq":{"enabled":true,"mediafolders":"/movies = movies"}}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	_ = config.GetConfig().LoadConfig(context.Background(), &p)
	require.Equal(t, "10.0.0.9", p.URL)
}
