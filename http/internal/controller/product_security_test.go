package controller

import (
	"encoding/json"
	"http/internal/middleware"
	"http/internal/service"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/markbates/goth"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestProductOwnershipPostgres(t *testing.T) {
	dsn := os.Getenv("OPSBUDDY_TEST_DSN")
	if dsn == "" {
		t.Skip("OPSBUDDY_TEST_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	tx := db.Begin()
	defer tx.Rollback()
	for _, statement := range []string{
		`CREATE TEMP TABLE users (id bigint PRIMARY KEY, username text, email text, name text, avatar_url text, provider text, provider_id text, access_token text, created_at timestamptz, updated_at timestamptz)`,
		`CREATE TEMP TABLE products (id bigserial PRIMARY KEY, name text, description text, user_id bigint, auth_token uuid DEFAULT gen_random_uuid(), health_api text, created_at timestamptz, updated_at timestamptz)`,
		`CREATE TEMP TABLE logs (id bigserial PRIMARY KEY, product_id bigint, log_data text, timestamp timestamptz)`,
		`CREATE TEMP TABLE downtimes (id bigserial PRIMARY KEY, product_id bigint, start_time timestamptz, end_time timestamptz, status text, is_notification_sent boolean)`,
		`CREATE TEMP TABLE quick_fixes (id bigserial PRIMARY KEY, product_id bigint, downtime_id bigint, title text, description text, created_at timestamptz)`,
		`INSERT INTO users (id, username) VALUES (1, 'owner'), (2, 'other')`,
		`INSERT INTO products (name, user_id) VALUES ('own service', 1), ('other service', 2)`,
	} {
		if err := tx.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	oldSecret := service.JWT_SECRET
	service.JWT_SECRET = "test-only-product-ownership-secret"
	defer func() { service.JWT_SECRET = oldSecret }()
	token, err := service.GenerateJWT(goth.User{UserID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group("/api", middleware.JwtMiddleware())
	NewProductController(tx, api)
	NewLogsController(tx, api)
	NewDowntimeController(tx, api)
	NewAnalyticsController(tx, api)
	NewQuickFixesController(tx, api)
	request := func(method, path, body, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/products/2", "", 404},
		{"PUT", "/api/products/2", `{"name":"stolen"}`, 404},
		{"DELETE", "/api/products/2", "", 404},
		{"GET", "/api/products/user/2", "", 403},
		{"GET", "/api/products/2/logs", "", 404},
		{"GET", "/api/products/2/downtime", "", 404},
		{"GET", "/api/products/2/uptime-stats", "", 404},
		{"GET", "/api/logs?product_id=2", "", 404},
		{"GET", "/api/downtime?product_id=2", "", 404},
		{"GET", "/api/analytics/uptime?product_id=2", "", 404},
		{"GET", "/api/quick-fixes?product_id=2", "", 404},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			rec := request(tc.method, tc.path, tc.body, token)
			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}
		})
	}
	var name string
	if err := tx.Raw("SELECT name FROM products WHERE id = 2").Scan(&name).Error; err != nil || name != "other service" {
		t.Fatalf("other user's product changed: %q, %v", name, err)
	}
	for _, path := range []string{"/api/products", "/api/products/search?q=service", "/api/products/user/1"} {
		rec := request("GET", path, "", token)
		var result struct {
			Data []struct {
				UserID uint `json:"user_id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if rec.Code != 200 || len(result.Data) != 1 || result.Data[0].UserID != 1 {
			t.Errorf("unscoped list at %s", path)
		}
	}
	rec := request("GET", "/api/products/count", "", token)
	var count struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &count)
	if rec.Code != 200 || count.Count != 1 {
		t.Errorf("unscoped count: %d", count.Count)
	}
	if rec := request("GET", "/api/products/1", "", ""); rec.Code != 401 {
		t.Errorf("anonymous request: %d", rec.Code)
	}
	badToken, _ := service.GenerateJWT(goth.User{UserID: "not-a-number"})
	if rec := request("GET", "/api/products", "", badToken); rec.Code != 401 {
		t.Errorf("invalid user id: %d", rec.Code)
	}
	for _, path := range []string{
		"/api/products/1/logs", "/api/products/1/downtime", "/api/products/1/uptime-stats",
		"/api/logs?product_id=1", "/api/downtime?product_id=1", "/api/analytics/uptime?product_id=1", "/api/quick-fixes?product_id=1",
	} {
		if rec := request("GET", path, "", token); rec.Code != 200 {
			t.Errorf("owner report %s: %d", path, rec.Code)
		}
	}
	if rec := request("GET", "/api/products/1", "", token); rec.Code != 200 {
		t.Errorf("owner read: %d", rec.Code)
	}
	if rec := request("PUT", "/api/products/1", `{"name":"updated"}`, token); rec.Code != 200 {
		t.Errorf("owner update: %d", rec.Code)
	}
	rec = request("POST", "/api/products", `{"name":"new service","user_id":2,"user":{"id":2},"auth_token":"00000000-0000-0000-0000-000000000001"}`, token)
	var created struct {
		Data struct {
			UserID    uint   `json:"user_id"`
			AuthToken string `json:"auth_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if rec.Code != 201 || created.Data.UserID != 1 || created.Data.AuthToken == "00000000-0000-0000-0000-000000000001" {
		t.Errorf("unsafe create: status=%d, owner=%d", rec.Code, created.Data.UserID)
	}
	if rec := request("DELETE", "/api/products/1", "", token); rec.Code != 200 {
		t.Errorf("owner delete: %d", rec.Code)
	}
}
