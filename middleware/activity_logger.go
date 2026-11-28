package middleware

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/models"
	"github.com/justynwen0/project-management-API/repositories"
	"github.com/justynwen0/project-management-API/services"
)

// ActivityLogger mencatat aktivitas board/list/card secara otomatis setelah
// request POST/PUT/DELETE berhasil (2xx), tanpa mengubah handler existing.
//
// Pencatatan bersifat best-effort: kegagalan mencatat TIDAK pernah
// menggagalkan atau mengubah response request utama.
func ActivityLogger(service services.ActivityLogService, repo repositories.ActivityLogRepository) fiber.Handler {
	return func(c *fiber.Ctx) error {
		method := c.Method()

		// Untuk DELETE list/card, board harus diresolusi SEBELUM handler
		// berjalan karena datanya akan hilang setelahnya.
		var preBoard *models.Board
		if method == fiber.MethodDelete {
			preBoard = resolveBoard(c, repo)
		}

		if err := c.Next(); err != nil {
			return err
		}

		status := c.Response().StatusCode()
		if status < 200 || status >= 300 {
			return nil
		}
		if method != fiber.MethodPost && method != fiber.MethodPut && method != fiber.MethodDelete {
			return nil
		}

		// Identitas user dari JWT (di-set jwtware pada Locals "user").
		token, ok := c.Locals("user").(*jwt.Token)
		if !ok || token == nil {
			return nil
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			return nil
		}
		pubIDStr, _ := claims["pub_id"].(string)
		userPublicID, err := uuid.Parse(pubIDStr)
		if err != nil {
			return nil
		}
		userInternalID := int64(0)
		if raw, ok := claims["user_id"].(float64); ok {
			userInternalID = int64(raw)
		}

		actionType, description, board := classify(c, repo, preBoard)
		if board == nil || actionType == "" {
			return nil
		}

		// Catat di goroutine terpisah agar response tidak tertunda.
		go func() {
			defer func() { _ = recover() }()
			_ = service.RecordActivity(board, userInternalID, userPublicID, actionType, description, map[string]any{
				"method": method,
				"path":   c.Path(),
			})
		}()

		return nil
	}
}

// classify memetakan route + method ke action_type dan board terkait.
func classify(c *fiber.Ctx, repo repositories.ActivityLogRepository, preBoard *models.Board) (models.ActionType, string, *models.Board) {
	method := c.Method()
	route := c.Route().Path

	switch {
	// ---- Board ----
	case (route == "/api/v1/boards/" || route == "/api/v1/boards") && method == fiber.MethodPost:
		data := parseResponseData(c)
		boardID, _ := data["public_id"].(string)
		board, err := repo.FindBoardByPublicID(boardID)
		if err != nil {
			return "", "", nil
		}
		return models.ActionProjectCreated, "Membuat proyek " + quoted(titleOf(data)), board

	case strings.HasPrefix(route, "/api/v1/boards/:id") && !strings.Contains(route, "members"):
		board, err := repo.FindBoardByPublicID(c.Params("id"))
		if err != nil {
			return "", "", nil
		}
		if method == fiber.MethodPut {
			return models.ActionProjectUpdated, "Memperbarui proyek " + quoted(board.Title), board
		}
		return "", "", nil

	case strings.Contains(route, "/api/v1/boards/:id/members"):
		board, err := repo.FindBoardByPublicID(c.Params("id"))
		if err != nil {
			return "", "", nil
		}
		if method == fiber.MethodPost {
			return models.ActionMemberAdded, "Menambahkan anggota ke proyek " + quoted(board.Title), board
		}
		if method == fiber.MethodDelete {
			return models.ActionMemberRemoved, "Mengeluarkan anggota dari proyek " + quoted(board.Title), board
		}
		return "", "", nil

	// ---- List ----
	case (route == "/api/v1/lists/" || route == "/api/v1/lists") && method == fiber.MethodPost:
		data := parseResponseData(c)
		boardID, _ := data["board_public_id"].(string)
		board, err := repo.FindBoardByPublicID(boardID)
		if err != nil {
			return "", "", nil
		}
		return models.ActionListCreated, "Membuat list " + quoted(titleOf(data)), board

	case strings.HasPrefix(route, "/api/v1/lists/:id"):
		if method == fiber.MethodDelete {
			if preBoard == nil {
				return "", "", nil
			}
			return models.ActionListDeleted, "Menghapus list", preBoard
		}
		board, err := repo.FindBoardByListPublicID(c.Params("id"))
		if err != nil {
			return "", "", nil
		}
		if method == fiber.MethodPut {
			return models.ActionListUpdated, "Memperbarui list", board
		}
		return "", "", nil

	// ---- Card ----
	case (route == "/api/v1/cards/" || route == "/api/v1/cards") && method == fiber.MethodPost:
		var body struct {
			ListID string `json:"list_id"`
		}
		_ = json.Unmarshal(c.Body(), &body)
		if body.ListID == "" {
			return "", "", nil
		}
		board, err := repo.FindBoardByListPublicID(body.ListID)
		if err != nil {
			return "", "", nil
		}
		data := parseResponseData(c)
		return models.ActionCardCreated, "Membuat kartu " + quoted(titleOf(data)), board

	case strings.Contains(route, "/api/v1/cards/:id/assignees"):
		board, err := repo.FindBoardByCardPublicID(c.Params("id"))
		if err != nil {
			return "", "", nil
		}
		if method == fiber.MethodPost {
			return models.ActionTaskAssigned, "Menugaskan anggota ke kartu", board
		}
		if method == fiber.MethodDelete {
			return models.ActionTaskUnassigned, "Membatalkan penugasan anggota dari kartu", board
		}
		return "", "", nil

	case strings.HasPrefix(route, "/api/v1/cards/:id"):
		if method == fiber.MethodDelete {
			if preBoard == nil {
				return "", "", nil
			}
			return models.ActionCardDeleted, "Menghapus kartu", preBoard
		}
		board, err := repo.FindBoardByCardPublicID(c.Params("id"))
		if err != nil {
			return "", "", nil
		}
		if method == fiber.MethodPut {
			return models.ActionCardUpdated, "Memperbarui kartu", board
		}
		return "", "", nil
	}

	return "", "", nil
}

// resolveBoard dipakai sebelum handler untuk request DELETE.
//
// PENTING: fungsi ini berjalan SEBELUM c.Next(), saat route final belum
// ter-match oleh Fiber, jadi c.Route().Path belum bisa diandalkan di sini.
// Karena itu ID entitas diambil langsung dari segmen URL request
// (pola: /api/v1/lists/<public_id> dan /api/v1/cards/<public_id>).
func resolveBoard(c *fiber.Ctx, repo repositories.ActivityLogRepository) *models.Board {
	parts := strings.Split(strings.Trim(c.Path(), "/"), "/")
	if len(parts) != 4 || parts[0] != "api" || parts[1] != "v1" {
		return nil
	}
	switch parts[2] {
	case "lists":
		board, err := repo.FindBoardByListPublicID(parts[3])
		if err == nil {
			return board
		}
	case "cards":
		board, err := repo.FindBoardByCardPublicID(parts[3])
		if err == nil {
			return board
		}
	}
	return nil
}

// parseResponseData membaca field "data" dari envelope response JSON
// (utils.Response) untuk mengambil public_id / title entitas yang dibuat.
func parseResponseData(c *fiber.Ctx) map[string]any {
	body := c.Response().Body()
	if len(body) == 0 {
		return map[string]any{}
	}
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data == nil {
		return map[string]any{}
	}
	return envelope.Data
}

func titleOf(data map[string]any) string {
	title, _ := data["title"].(string)
	return strings.TrimSpace(title)
}

func quoted(title string) string {
	if title == "" {
		return ""
	}
	return "\"" + title + "\""
}
