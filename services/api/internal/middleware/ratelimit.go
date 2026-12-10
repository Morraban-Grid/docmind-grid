package middleware

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/ratelimit"
)

// KeyFunc identifies who a request counts against.
type KeyFunc func(*gin.Context) string

// ByClientIP keys requests by client address (see Gin's trusted proxy settings).
func ByClientIP(c *gin.Context) string { return c.ClientIP() }

// ByUser keys requests by the authenticated user; use after RequireAuth.
func ByUser(c *gin.Context) string {
	if id, ok := c.Get(UserIDKey); ok {
		if s, ok := id.(interface{ String() string }); ok {
			return s.String()
		}
	}
	return c.ClientIP()
}

// RateLimit answers 429 with Retry-After when the key exceeds its rate. A nil limiter disables it.
func RateLimit(l *ratelimit.Limiter, key KeyFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if l == nil {
			c.Next()
			return
		}
		if ok, wait := l.Allow(key(c)); !ok {
			tooMany(c, wait, "too many requests")
			return
		}
		c.Next()
	}
}

// ConcurrencyLimit answers 429 while the key already has the maximum requests in flight.
func ConcurrencyLimit(g *ratelimit.Gate, key KeyFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if g == nil {
			c.Next()
			return
		}
		release, ok := g.Acquire(key(c))
		if !ok {
			tooMany(c, 5*time.Second, "too many questions in progress")
			return
		}
		defer release()
		c.Next()
	}
}

func tooMany(c *gin.Context, wait time.Duration, message string) {
	seconds := max(1, int(math.Ceil(wait.Seconds())))
	c.Header("Retry-After", strconv.Itoa(seconds))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
		"error": message + ", try again in " + strconv.Itoa(seconds) + " seconds",
	})
}
