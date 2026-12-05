package middleware

import (
	"errors"
	"http/internal/database"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ProductOwner protects both product paths and query-based reporting endpoints.
func ProductOwner(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetUint("userID")
		if userID == 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			return
		}
		rawID := c.Param("product_id")
		if rawID == "" {
			rawID = c.Query("product_id")
		}
		productID, err := strconv.ParseUint(rawID, 10, 32)
		if err != nil || productID == 0 {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Invalid product ID"})
			return
		}
		var product database.Product
		err = db.Select("id").Where("id = ? AND user_id = ?", productID, userID).First(&product).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "Product not found"})
			return
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to check product access"})
			return
		}
		c.Next()
	}
}
