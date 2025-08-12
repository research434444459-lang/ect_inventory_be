package auth

import (
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
)

func WithCORS() fiber.Handler {
	allow := os.Getenv("CORS_ORIGIN")
	return func(c *fiber.Ctx) error {
		if allow != "" {
			c.Set("Access-Control-Allow-Origin", allow)
		}
		c.Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		if c.Method() == fiber.MethodOptions {
			return c.SendStatus(fiber.StatusNoContent)
		}
		return c.Next()
	}
}

func RequireAdmin() fiber.Handler {
	return func(c *fiber.Ctx) error {
		token := c.Get("Authorization")
		want := "Bearer " + os.Getenv("ADMIN_TOKEN")
		if want == "Bearer " || token == "" || !strings.EqualFold(token, want) {
			return c.Status(fiber.StatusUnauthorized).SendString("unauthorized")
		}
		return c.Next()
	}
}
