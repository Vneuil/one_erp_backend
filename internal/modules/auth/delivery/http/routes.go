package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string) {
	auth := router.Group("/auth")

	auth.Post("/register", h.Register)
	auth.Post("/login", h.Login)
	auth.Post("/forgot-password", h.ForgotPassword)
	auth.Post("/reset-password", h.ResetPassword)
	auth.Get("/me", middleware.Protected(jwtSecret), h.GetMe)
	auth.Put("/me/password", middleware.Protected(jwtSecret), h.ChangePassword)
	auth.Put("/me/preferences", middleware.Protected(jwtSecret), h.UpdatePreferences)
	auth.Post("/me/signature", middleware.Protected(jwtSecret), h.UploadMySignature)
	auth.Get("/me/signature", middleware.Protected(jwtSecret), h.GetMySignature)
	auth.Delete("/me/signature", middleware.Protected(jwtSecret), h.DeleteMySignature)
	auth.Post("/me/background", middleware.Protected(jwtSecret), h.UploadMyBackground)
	auth.Get("/me/background", middleware.Protected(jwtSecret), h.GetMyBackground)
	auth.Delete("/me/background", middleware.Protected(jwtSecret), h.DeleteMyBackground)
	auth.Get("/users/:id/signature", middleware.Protected(jwtSecret), h.GetUserSignature)
	auth.Get("/company-signers", middleware.Protected(jwtSecret), h.ListCompanySigners)
	auth.Get("/companies", middleware.Protected(jwtSecret), h.ListCompanies)
	auth.Post("/switch-company", middleware.Protected(jwtSecret), h.SwitchCompany)
}
