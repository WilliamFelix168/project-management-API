package controllers

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/justynwen0/project-management-API/services"
	"github.com/justynwen0/project-management-API/utils"
)

type ActivityLogController struct {
	service services.ActivityLogService
}

func NewActivityLogController(service services.ActivityLogService) *ActivityLogController {
	return &ActivityLogController{service: service}
}

// GetBoardActivities menangani:
//   - GET /api/v1/boards/:board_id/activities?page=1&limit=20  (kanonis)
//   - GET /api/projects/:projectId/activities?page=1&limit=20  (alias untuk
//     aplikasi mobile yang sudah terlanjur memakai path ini)
func (ctrl *ActivityLogController) GetBoardActivities(c *fiber.Ctx) error {
	boardID := c.Params("board_id")
	if boardID == "" {
		boardID = c.Params("projectId")
	}

	page, err := strconv.Atoi(c.Query("page", strconv.Itoa(services.DefaultActivityPage)))
	if err != nil || page < 1 {
		return utils.BadRequest(c, "Parameter page tidak valid", "page harus berupa bilangan bulat >= 1")
	}
	limit, err := strconv.Atoi(c.Query("limit", strconv.Itoa(services.DefaultActivityLimit)))
	if err != nil || limit < 1 {
		return utils.BadRequest(c, "Parameter limit tidak valid", "limit harus berupa bilangan bulat >= 1")
	}

	items, total, totalPages, err := ctrl.service.GetBoardActivities(boardID, page, limit)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrInvalidBoardID):
			return utils.BadRequest(c, "Format board id tidak valid", err.Error())
		case errors.Is(err, services.ErrBoardNotFoundForActivity):
			return utils.NotFound(c, "Board tidak ditemukan", err.Error())
		default:
			return utils.InternalServerError(c, "Gagal mengambil data aktivitas", err.Error())
		}
	}

	return utils.SuccessPagination(c, "Berhasil mengambil data aktivitas", items, utils.PaginationMeta{
		Page:      page,
		Limit:     limit,
		Total:     int(total),
		TotalPage: totalPages,
	})
}
