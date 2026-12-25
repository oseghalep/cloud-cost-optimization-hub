package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/oseghalep/cloud-cost-optimization-hub/backend/internal/models"
	"github.com/oseghalep/cloud-cost-optimization-hub/backend/internal/repository/postgres"
	driver "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func listRecommendations(h *RecommendationHandler, user, query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/recommendations"+query, nil)
	c.Set("userID", user)
	h.List(c)
	return w
}

func TestListRecommendationsPagination(t *testing.T) {
	const scope = "JOIN cloud_accounts ON cloud_accounts.id = recommendations.account_id WHERE cloud_accounts.user_id = \\$1 AND recommendations.status = \\$2"
	const order = " ORDER BY recommendations.potential_savings DESC, recommendations.id ASC LIMIT \\$3"

	for _, tt := range []struct {
		name          string
		query         string
		limit, offset int
		total         int
	}{
		{"defaults", "", 20, 0, 1},
		{"explicit first page", "?limit=10&offset=0", 10, 0, 1},
		{"last page", "?limit=2&offset=2", 2, 2, 3},
		{"past end", "?offset=20", 20, 20, 3},
		{"empty", "?limit=5", 5, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			conn, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			db, err := gorm.Open(driver.New(driver.Config{Conn: conn}), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			handler := NewRecommendationHandler(postgres.NewRecommendationRepository(db), nil)

			savings := float64(tt.total) * 10.5
			mock.ExpectQuery("SELECT COUNT.*SUM.*"+scope+"$").
				WithArgs("user-a", "pending").
				WillReturnRows(sqlmock.NewRows([]string{"total", "total_savings"}).AddRow(tt.total, savings))
			rows := sqlmock.NewRows([]string{"title", "potential_savings"})
			if tt.offset < tt.total {
				rows.AddRow("resize", 10.5)
			}
			if tt.offset == 0 {
				mock.ExpectQuery(scope+order+"$").WithArgs("user-a", "pending", tt.limit).WillReturnRows(rows)
			} else {
				mock.ExpectQuery(scope+order+" OFFSET \\$4$").WithArgs("user-a", "pending", tt.limit, tt.offset).WillReturnRows(rows)
			}

			w := listRecommendations(handler, "user-a", tt.query)
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusOK {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
			var page struct {
				Total, Limit, Offset int
				TotalSavings         float64 `json:"total_savings"`
				Data                 []models.Recommendation
			}
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if page.Limit != tt.limit || page.Offset != tt.offset || page.Total != tt.total || page.TotalSavings != savings {
				t.Errorf("unexpected metadata: %s", w.Body.String())
			}
			if tt.offset >= tt.total {
				if page.Data == nil || len(page.Data) != 0 {
					t.Errorf("expected data: [], got %s", w.Body.String())
				}
			} else if len(page.Data) != 1 || page.Data[0].Title != "resize" {
				t.Errorf("unexpected data: %s", w.Body.String())
			}
		})
	}
}

func TestListRecommendationsRejectsInvalidRequests(t *testing.T) {
	h := &RecommendationHandler{}
	if w := listRecommendations(h, "", "?limit=0"); w.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated request returned %d", w.Code)
	}
	for _, query := range []string{"?limit=0", "?limit=-1", "?limit=", "?limit=abc", "?limit=999999999999999999999", "?offset=-1", "?offset=1.5", "?offset="} {
		if w := listRecommendations(h, "user-a", query); w.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d, want 400", query, w.Code)
		}
	}
}
