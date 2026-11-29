package routes

import (
	"log"

	"github.com/gofiber/fiber/v2"
	jwtware "github.com/gofiber/jwt/v3"
	"github.com/joho/godotenv"
	"github.com/justynwen0/project-management-API/config"
	"github.com/justynwen0/project-management-API/controllers"
	"github.com/justynwen0/project-management-API/utils"
)

func Setup(app *fiber.App,
	uc *controllers.UserController,
	bc *controllers.BoardController,
	lc *controllers.ListController,
	cc *controllers.CardController,
	dc *controllers.DashboardController,
		ac *controllers.ActivityLogController,
	sc *controllers.SyncController,
	cmc *controllers.CommentController,
	activityLogger fiber.Handler) {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}
	app.Post("/v1/auth/register", uc.Register)
	app.Post("/v1/auth/login", uc.Login)

	// JWT protected routes
	jwtMiddleware := jwtware.New(jwtware.Config{
		SigningKey: []byte(config.AppConfig.JWTSecret),
		ContextKey: "user",
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			return utils.Unauthorized(c, "Error unauthorized", err.Error())
		},
	})
	api := app.Group("/api/v1", jwtMiddleware)

	// Pencatat aktivitas otomatis untuk route board/list/card di bawah.
	api.Use(activityLogger)

	// Alias Team Activity Feed untuk aplikasi mobile yang sudah terlanjur
	// memakai path /api/projects/:projectId/activities.
	legacyProjects := app.Group("/api/projects", jwtMiddleware)
	legacyProjects.Get("/:projectId/activities", ac.GetBoardActivities)

	//user
	userGroup := api.Group("/users")
	userGroup.Get("/me", uc.GetCurrentUser)       // /api/v1/users/me
	userGroup.Put("/me", uc.UpdateCurrentUser)    // /api/v1/users/me
	userGroup.Get("/:page", uc.GetUserPagination) // /api/v1/users/page?filter=&sort=-id&page=1&limit=20
	userGroup.Get("/:id", uc.GetUser)             //  /api/v1/users/id
	userGroup.Put("/:id", uc.UpdateUser)          // /api/v1/users/id
	userGroup.Delete("/:id", uc.DeleteUser)       // /api/v1/users/id

	//board
	boardGroup := api.Group("/boards")
	boardGroup.Post("/", bc.CreateBoard)                    // /api/v1/boards
	boardGroup.Put("/:id", bc.UpdateBoard)                  // /api/v1/boards/id
	boardGroup.Delete("/:id", bc.DeleteBoard)                // /api/v1/boards/id
	boardGroup.Post("/:id/members", bc.AddBoardMember)      // /api/v1/boards/id/members
	boardGroup.Delete("/:id/members", bc.RemoveBoardMember) // /api/v1/boards/id/members
	boardGroup.Get("/my", bc.GetMyBoardPaginate)            // /api/v1/boards/my
	boardGroup.Get("/:board_id/lists", lc.GetListOnBoard)   // /api/v1/boards/board_id
	boardGroup.Get("/:id", bc.GetBoardById)                 // /api/v1/boards/id
	boardGroup.Get("/:board_id/members", bc.GetBoardMembers)
	boardGroup.Get("/:board_id/activities", ac.GetBoardActivities) // /api/v1/boards/board_id/activities

	//list
	listGroup := api.Group("/lists")
	listGroup.Get("/:id/cards", cc.GetCardOnList) // /api/v1/lists/id/cardsp
	listGroup.Post("/", lc.CreateList)            // /api/v1/lists
	listGroup.Put("/:id", lc.UpdateList)          // /api/v1/lists/id
	listGroup.Delete("/:id", lc.DeleteList)       // /api/v1/lists/id

	//card
	cardGroup := api.Group("/cards")
	cardGroup.Post("/", cc.CreateCard)
	cardGroup.Put("/:id", cc.UpdateCard)
	cardGroup.Delete("/:id", cc.DeleteCard)
	cardGroup.Get("/:id", cc.GetCardDetail)
	cardGroup.Post("/:id/assignees", cc.AddCardAssignees)
	cardGroup.Delete("/:id/assignees", cc.RemoveCardAssignees)
	cardGroup.Get("/:id/comments", cmc.GetCardComments)
	cardGroup.Post("/:id/comments", cmc.CreateCardComment)

	//comment
	commentGroup := api.Group("/comments")
	commentGroup.Put("/:comment_id", cmc.UpdateComment)
	commentGroup.Delete("/:comment_id", cmc.DeleteComment)

	// Offline Mode & Automatic Synchronization (fitur tambahan).
	// Health check bersifat publik agar aplikasi bisa membedakan
	// "ada jaringan" dari "backend bisa dijangkau".
	app.Get("/api/health", sc.HealthCheck)
	syncGroup := api.Group("/sync")
	syncGroup.Post("/push", sc.Push)     // /api/v1/sync/push
	syncGroup.Get("/pull", sc.Pull)      // /api/v1/sync/pull
	syncGroup.Get("/status", sc.Status)  // /api/v1/sync/status

	//dashboard
	dashboardGroup := api.Group("/dashboard")
	dashboardGroup.Get("/workload", dc.GetWorkload)
	dashboardGroup.Get("/task-percentage", dc.GetTaskPercentage)

	app.Get("/test-workload", dc.GetWorkload)
	app.Get("/test-task-percentage", dc.GetTaskPercentage)

}
