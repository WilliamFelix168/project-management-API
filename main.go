package main

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/justynwen0/project-management-API/config"
	"github.com/justynwen0/project-management-API/controllers"
	"github.com/justynwen0/project-management-API/database/seed"
	"github.com/justynwen0/project-management-API/middleware"
	"github.com/justynwen0/project-management-API/repositories"
	"github.com/justynwen0/project-management-API/routes"
	"github.com/justynwen0/project-management-API/services"
)

func main() {
	config.LoadEnv()
	config.ConnectDB()

	seed.SeedAdmin()
	app := fiber.New()

	app.Use(cors.New(cors.Config{
		AllowOrigins:     "http://localhost:5173, http://10.0.2.2:3030",
		AllowMethods:     "GET,POST,PUT,DELETE,OPTIONS",
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
		AllowCredentials: true,
	}))

	// user
	userRepo := repositories.NewUserRepository()
	userService := services.NewUserService(userRepo)
	userController := controllers.NewUserController(userService)

	// board
	boardRepo := repositories.NewBoardRepository()
	boardMemberRepo := repositories.NewBoardMemberRepository()
	boardService := services.NewBoardService(boardRepo, userRepo, boardMemberRepo)
	boardController := controllers.NewBoardController(boardService)

	// list
	listPosRepo := repositories.NewListPositionRepository()
	listRepo := repositories.NewListRepositories()
	listService := services.NewListService(listRepo, boardRepo, listPosRepo)
	listController := controllers.NewListController(listService)

	// card
	cardRepo := repositories.NewCardRepository()
	cardService := services.NewCardService(cardRepo, listRepo, userRepo)
	cardController := controllers.NewCardController(cardService)

	// dashboard
	dashboardService := services.NewDashboardService(cardRepo)
	dashboardController := controllers.NewDashboardController(dashboardService)

	// activity log (Team Activity Feed)
	activityRepo := repositories.NewActivityLogRepository()
	activityService := services.NewActivityLogService(activityRepo)
	activityController := controllers.NewActivityLogController(activityService)
	activityLogger := middleware.ActivityLogger(activityService, activityRepo)

	// offline sync (Team Offline Mode & Automatic Synchronization)
	syncService := services.NewSyncService()
	syncController := controllers.NewSyncController(syncService)

	// comment
	commentRepo := repositories.NewCommentRepository()
	commentService := services.NewCommentService(commentRepo, cardRepo, userRepo)
	commentController := controllers.NewCommentController(commentService)

	routes.Setup(app, userController, boardController, listController, cardController, dashboardController, activityController, syncController, commentController, activityLogger)

	port := config.AppConfig.AppPort
	log.Println("Server is running on port :", port)
	log.Fatal(app.Listen(":" + port))
}
