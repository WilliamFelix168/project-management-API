package controllers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/justynwen0/project-management-API/models"
	"github.com/justynwen0/project-management-API/services"
	"github.com/justynwen0/project-management-API/utils"
)

type CommentController struct {
	service services.CommentService
}

func NewCommentController(service services.CommentService) *CommentController {
	return &CommentController{service: service}
}

func (c *CommentController) GetCardComments(ctx *fiber.Ctx) error {
	cardID := ctx.Params("id")
	comments, err := c.service.ListByCard(cardID)
	if err != nil {
		return mapCommentError(ctx, err, "Gagal mengambil komentar")
	}
	return utils.Success(ctx, "Berhasil mengambil komentar", comments)
}

func (c *CommentController) CreateCardComment(ctx *fiber.Ctx) error {
	cardID := ctx.Params("id")
	userPublicID, err := jwtUserPublicID(ctx)
	if err != nil {
		return utils.Unauthorized(ctx, "Unauthorized", err.Error())
	}

	var req models.CreateCommentRequest
	if err := ctx.BodyParser(&req); err != nil {
		return utils.BadRequest(ctx, "Gagal membaca data komentar", err.Error())
	}

	created, err := c.service.Create(cardID, userPublicID, &req)
	if err != nil {
		return mapCommentError(ctx, err, "Gagal menambahkan komentar")
	}
	return utils.Created(ctx, "Komentar berhasil ditambahkan", created)
}

func (c *CommentController) UpdateComment(ctx *fiber.Ctx) error {
	commentID := ctx.Params("comment_id")
	userPublicID, err := jwtUserPublicID(ctx)
	if err != nil {
		return utils.Unauthorized(ctx, "Unauthorized", err.Error())
	}

	var req models.UpdateCommentRequest
	if err := ctx.BodyParser(&req); err != nil {
		return utils.BadRequest(ctx, "Gagal membaca data komentar", err.Error())
	}

	updated, err := c.service.Update(commentID, userPublicID, &req)
	if err != nil {
		return mapCommentError(ctx, err, "Gagal memperbarui komentar")
	}
	return utils.Success(ctx, "Komentar berhasil diperbarui", updated)
}

func (c *CommentController) DeleteComment(ctx *fiber.Ctx) error {
	commentID := ctx.Params("comment_id")
	userPublicID, err := jwtUserPublicID(ctx)
	if err != nil {
		return utils.Unauthorized(ctx, "Unauthorized", err.Error())
	}

	if err := c.service.Delete(commentID, userPublicID); err != nil {
		return mapCommentError(ctx, err, "Gagal menghapus komentar")
	}
	return utils.Success(ctx, "Komentar berhasil dihapus", fiber.Map{"id": commentID})
}

func mapCommentError(ctx *fiber.Ctx, err error, fallback string) error {
	switch {
	case errors.Is(err, services.ErrInvalidCardID),
		errors.Is(err, services.ErrInvalidCommentID),
		errors.Is(err, services.ErrEmptyCommentContent),
		errors.Is(err, services.ErrInvalidParentCommentID),
		errors.Is(err, services.ErrParentCommentNotFound):
		return utils.BadRequest(ctx, fallback, err.Error())
	case errors.Is(err, services.ErrCardNotFound),
		errors.Is(err, services.ErrCommentNotFound):
		return utils.NotFound(ctx, fallback, err.Error())
	case errors.Is(err, services.ErrForbiddenCommentAction):
		return ctx.Status(fiber.StatusForbidden).JSON(utils.Response{
			Status:       "Error Forbidden",
			ResponseCode: fiber.StatusForbidden,
			Message:      fallback,
			Error:        err.Error(),
		})
	default:
		return utils.InternalServerError(ctx, fallback, err.Error())
	}
}
