package controllers

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v4"
	"github.com/justynwen0/project-management-API/models"
	"github.com/justynwen0/project-management-API/services"
)

// SyncController mengekspos endpoint Offline Mode & Automatic
// Synchronization. Kontrak JSON endpoint sync mengikuti DTO pada
// models/sync.go (bukan envelope utils existing) karena dikonsumsi
// langsung oleh SyncEngine di aplikasi mobile.
type SyncController struct {
	service services.SyncService
}

func NewSyncController(service services.SyncService) *SyncController {
	return &SyncController{service: service}
}

// HealthCheck menangani GET /api/health (publik).
// Dipakai aplikasi untuk membedakan "ada jaringan" dari
// "backend benar-benar bisa dijangkau".
func (ctrl *SyncController) HealthCheck(c *fiber.Ctx) error {
	if !ctrl.service.HealthOK(c.UserContext()) {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"status":      "degraded",
			"server_time": time.Now().UTC(),
		})
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"status":      "ok",
		"server_time": time.Now().UTC(),
	})
}

// Push menangani POST /api/v1/sync/push.
// Selalu 200 dengan status per operasi (applied/merged/conflict/
// duplicate/error) agar keberhasilan parsial tidak tertutup.
func (ctrl *SyncController) Push(c *fiber.Ctx) error {
	userPublicID, ok := syncUserPublicID(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "unauthorized"})
	}

	var req models.SyncPushRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request payload"})
	}
	if len(req.Operations) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "operations list must not be empty"})
	}

	resp, err := ctrl.service.PushOperations(c.UserContext(), userPublicID, req)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusOK).JSON(resp)
}

// Pull menangani GET /api/v1/sync/pull?cursor=...&board_public_id=...&limit=100.
func (ctrl *SyncController) Pull(c *fiber.Ctx) error {
	userPublicID, ok := syncUserPublicID(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "unauthorized"})
	}

	boardFilter := c.Query("board_public_id", "")
	if boardFilter == "" {
		boardFilter = c.Query("project_id", "")
	}
	limit, _ := strconv.Atoi(c.Query("limit", "100"))
	resp, err := ctrl.service.PullChanges(
		c.UserContext(),
		userPublicID,
		c.Query("cursor", ""),
		boardFilter,
		limit,
	)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusOK).JSON(resp)
}

// Status menangani GET /api/v1/sync/status.
func (ctrl *SyncController) Status(c *fiber.Ctx) error {
	if _, ok := syncUserPublicID(c); !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "unauthorized"})
	}
	resp, err := ctrl.service.GetSyncStatus(c.UserContext())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusOK).JSON(resp)
}

// syncUserPublicID membaca pub_id dari JWT yang dipasang jwtware pada
// Locals "user" — pola yang sama dengan middleware ActivityLogger.
func syncUserPublicID(c *fiber.Ctx) (string, bool) {
	token, ok := c.Locals("user").(*jwt.Token)
	if !ok || token == nil {
		return "", false
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", false
	}
	pubID, ok := claims["pub_id"].(string)
	return pubID, ok && pubID != ""
}
