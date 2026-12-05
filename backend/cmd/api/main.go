package main

import (
	"bobbybookmarks/internal/api"
	"bobbybookmarks/internal/database"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

func staticDir() string {
	for _, d := range []string{"./dist", "./hud", "../hud"} {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			return d
		}
	}
	return "./hud"
}

func main() {
	database.InitDB()
	database.EnsureSchema()
	app := fiber.New()
	app.Use(cors.New())

	api.RegisterRoutes(app)

	app.Get("/api/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "db": database.ResolvedDBPath})
	})

	dir := staticDir()
	log.Printf("Serving UI from " + dir)
	app.Static("/", dir)

	app.Get("/*", func(c *fiber.Ctx) error {
		return c.SendFile(dir + "/index.html")
	})

	distDir := database.ResolveRootPath("dist")
	indexFile := filepath.Join(distDir, "index.html")
	app.Static("/", distDir)

	app.Get("/*", func(c *fiber.Ctx) error {
		if strings.HasPrefix(c.Path(), "/api/") {
			return c.Status(404).JSON(fiber.Map{"error": "endpoint not found"})
		}
		return c.SendFile(indexFile)
	})

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "5000"
	}

	log.Printf("Server starting on port " + port)
	log.Fatal(app.Listen(":" + port))
}

