package handlers

import (
	"airboard/apierror"
	"airboard/emaildomain"
	"airboard/models"
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SettingsHandler struct {
	DB        *gorm.DB
	homeCache *HomeCache
	// emailDomains et onEmailDomainsChange : relecture des domaines autorisés après un changement
	emailDomains         *emaildomain.Policy
	onEmailDomainsChange func()
}

// UseEmailDomains branche la politique des domaines e-mail autorisés, invalidée (ainsi que
// onChange, l'état des sessions) quand l'admin change la liste.
func (h *SettingsHandler) UseEmailDomains(p *emaildomain.Policy, onChange func()) {
	h.emailDomains = p
	h.onEmailDomainsChange = onChange
}

// checkAllowedEmailDomains valide la liste saisie et refuse celle qui exclurait l'admin
// qui l'enregistre (il ne pourrait plus se connecter pour la corriger).
func (h *SettingsHandler) checkAllowedEmailDomains(c *gin.Context, raw string) (string, bool) {
	normalized, err := emaildomain.Normalize(raw)
	if err != nil {
		apierror.Respond(c, http.StatusBadRequest, fmt.Sprintf("Domaines e-mail autorisés : %v", err))
		return "", false
	}
	if normalized == "" {
		return "", true
	}
	var admin models.User
	if err := h.DB.Select("id", "email").First(&admin, c.GetUint("user_id")).Error; err != nil {
		apierror.Respond(c, http.StatusInternalServerError, "Failed to check administrator email")
		return "", false
	}
	if !emaildomain.Match(emaildomain.Parse(normalized), admin.Email) {
		apierror.Respond(c, http.StatusBadRequest, fmt.Sprintf(
			"Domaines e-mail autorisés : votre adresse (%s) n'en fait pas partie, vous ne pourriez plus vous connecter", admin.Email))
		return "", false
	}
	return normalized, true
}

// emailDomainsChanged applique tout de suite une nouvelle liste de domaines autorisés.
func (h *SettingsHandler) emailDomainsChanged(c *gin.Context, domains string) {
	log.Printf("[Settings] Domaines e-mail autorisés modifiés par l'utilisateur %d : %q", c.GetUint("user_id"), domains)
	h.emailDomains.Invalidate()
	if h.onEmailDomainsChange != nil {
		h.onEmailDomainsChange()
	}
}

func NewSettingsHandler(db *gorm.DB) *SettingsHandler {
	return &SettingsHandler{
		DB:        db,
		homeCache: homeCache,
	}
}

// GetAppSettings récupère les paramètres de l'application
func (h *SettingsHandler) GetAppSettings(c *gin.Context) {
	var settings models.AppSettings

	// Récupérer les paramètres (il ne devrait y en avoir qu'un seul)
	result := h.DB.First(&settings)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			// Créer les paramètres par défaut s'ils n'existent pas
			settings = models.AppSettings{
				AppName:         "Airboard",
				AppIcon:         "lucide:layout-dashboard",
				DashboardTitle:  "Dashboard",
				WelcomeMessage:  "Welcome to your application portal",
				HomePageMessage: "Discover your personalized workspace",
				SignupEnabled:   true,
				CustomPalettes:  "[]",
				NewsPerTab:      5,
			}

			if err := h.DB.Create(&settings).Error; err != nil {
				apierror.Respond(c, http.StatusInternalServerError, "Failed to create default settings")
				return
			}
		} else {
			apierror.Respond(c, http.StatusInternalServerError, "Failed to fetch app settings")
			return
		}
	}

	c.JSON(http.StatusOK, models.SuccessResponse{
		Message: "App settings retrieved successfully",
		Data:    settings,
	})
}

// UpdateAppSettings met à jour les paramètres de l'application
func (h *SettingsHandler) UpdateAppSettings(c *gin.Context) {
	var request models.AppSettingsRequest

	// Valider les données de la requête
	if err := c.ShouldBindJSON(&request); err != nil {
		apierror.InvalidBody(c, err)
		return
	}

	// Domaines e-mail autorisés : validés avant toute écriture
	var allowedDomains string
	if request.AllowedEmailDomains != nil {
		var ok bool
		if allowedDomains, ok = h.checkAllowedEmailDomains(c, *request.AllowedEmailDomains); !ok {
			return
		}
	}

	// Récupérer les paramètres existants
	var settings models.AppSettings
	domainsChanged := false
	result := h.DB.First(&settings)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			domainsChanged = allowedDomains != ""
			// Créer de nouveaux paramètres
			signupEnabled := true
			if request.SignupEnabled != nil {
				signupEnabled = *request.SignupEnabled
			}
			newsPerTab := request.NewsPerTab
			if newsPerTab <= 0 {
				newsPerTab = 5
			}
			settings = models.AppSettings{
				AppName:           request.AppName,
				AppIcon:           request.AppIcon,
				DashboardTitle:    request.DashboardTitle,
				WelcomeMessage:    request.WelcomeMessage,
				HomePageMessage:   request.HomePageMessage,
				SignupEnabled:     signupEnabled,
				DefaultGroupID:    request.DefaultGroupID,
				HeroImageURL:      request.HeroImageURL,
				HeroImageURLDark:  request.HeroImageURLDark,
				HeroImagePosition: request.HeroImagePosition,
				ColorPalette:      request.ColorPalette,
				CustomAccentColor: request.CustomAccentColor,
				CustomPalettes:    request.CustomPalettes,
				NewsPerTab:        newsPerTab,
			}
			settings.AllowedEmailDomains = allowedDomains
			settings.MCPEnabled = request.MCPEnabled != nil && *request.MCPEnabled

			if err := h.DB.Create(&settings).Error; err != nil {
				apierror.Respond(c, http.StatusInternalServerError, "Failed to create app settings")
				return
			}
		} else {
			apierror.Respond(c, http.StatusInternalServerError, "Failed to fetch app settings")
			return
		}
	} else {
		// Mettre à jour les paramètres existants
		settings.AppName = request.AppName
		settings.AppIcon = request.AppIcon
		settings.DashboardTitle = request.DashboardTitle
		settings.WelcomeMessage = request.WelcomeMessage
		settings.HomePageMessage = request.HomePageMessage
		if request.SignupEnabled != nil {
			settings.SignupEnabled = *request.SignupEnabled
		}
		settings.DefaultGroupID = request.DefaultGroupID
		settings.HeroImageURL = request.HeroImageURL
		settings.HeroImageURLDark = request.HeroImageURLDark
		settings.HeroImagePosition = request.HeroImagePosition
		settings.ColorPalette = request.ColorPalette
		settings.CustomAccentColor = request.CustomAccentColor
		settings.CustomPalettes = request.CustomPalettes
		if request.NewsPerTab > 0 {
			settings.NewsPerTab = request.NewsPerTab
		}
		if request.AllowedEmailDomains != nil && settings.AllowedEmailDomains != allowedDomains {
			settings.AllowedEmailDomains = allowedDomains
			domainsChanged = true
		}
		if request.MCPEnabled != nil && settings.MCPEnabled != *request.MCPEnabled {
			settings.MCPEnabled = *request.MCPEnabled
			log.Printf("[Settings] Connexion d'assistants IA (MCP) : %t, par l'utilisateur %d", settings.MCPEnabled, c.GetUint("user_id"))
		}

		if err := h.DB.Save(&settings).Error; err != nil {
			apierror.Respond(c, http.StatusInternalServerError, "Failed to update app settings")
			return
		}
	}

	if domainsChanged {
		h.emailDomainsChanged(c, settings.AllowedEmailDomains)
	}

	// Invalidate home cache
	if h.homeCache != nil {
		h.homeCache.InvalidateAppSettings()
	}

	c.JSON(http.StatusOK, models.SuccessResponse{
		Message: "App settings updated successfully",
		Data:    settings,
	})
}

// ResetAppSettings remet les paramètres aux valeurs par défaut
func (h *SettingsHandler) ResetAppSettings(c *gin.Context) {
	var settings models.AppSettings

	// Récupérer les paramètres existants
	result := h.DB.First(&settings)
	if result.Error != nil && result.Error != gorm.ErrRecordNotFound {
		apierror.Respond(c, http.StatusInternalServerError, "Failed to fetch app settings")
		return
	}

	// Remettre aux valeurs par défaut
	settings.AppName = "Airboard"
	settings.AppIcon = "lucide:layout-dashboard"
	settings.DashboardTitle = "Dashboard"
	settings.WelcomeMessage = "Welcome to your application portal"
	settings.HomePageMessage = "Discover your personalized workspace"
	settings.SignupEnabled = true
	settings.HeroImageURL = ""
	settings.HeroImageURLDark = ""
	settings.HeroImagePosition = "center center"
	settings.ColorPalette = "claude"
	settings.CustomAccentColor = "#d97757"
	settings.CustomPalettes = "[]"
	settings.NewsPerTab = 5
	// Les domaines e-mail autorisés et l'accès MCP (sécurité) ne sont pas remis à zéro avec l'apparence

	if result.Error == gorm.ErrRecordNotFound {
		// Créer de nouveaux paramètres avec les valeurs par défaut
		if err := h.DB.Create(&settings).Error; err != nil {
			apierror.Respond(c, http.StatusInternalServerError, "Failed to create default settings")
			return
		}
	} else {
		// Mettre à jour les paramètres existants
		if err := h.DB.Save(&settings).Error; err != nil {
			apierror.Respond(c, http.StatusInternalServerError, "Failed to reset app settings")
			return
		}
	}

	// Invalidate home cache
	if h.homeCache != nil {
		h.homeCache.InvalidateAppSettings()
	}

	c.JSON(http.StatusOK, models.SuccessResponse{
		Message: "App settings reset to defaults successfully",
		Data:    settings,
	})
}

// GetPublicSettings retourne les paramètres publics (palette, nom, icône) pour tous les utilisateurs authentifiés
func (h *SettingsHandler) GetPublicSettings(c *gin.Context) {
	var settings models.AppSettings
	result := h.DB.First(&settings)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			c.JSON(http.StatusOK, gin.H{
				"color_palette":       "claude",
				"custom_accent_color": "#d97757",
				"custom_palettes":     "[]",
				"app_name":            "Airboard",
				"app_icon":            "lucide:layout-dashboard",
			})
			return
		}
		apierror.Respond(c, http.StatusInternalServerError, "Failed to fetch settings")
		return
	}

	palette := settings.ColorPalette
	if palette == "" {
		palette = "claude"
	}
	customAccent := settings.CustomAccentColor
	if customAccent == "" {
		customAccent = "#d97757"
	}

	customPalettes := settings.CustomPalettes
	if customPalettes == "" {
		customPalettes = "[]"
	}

	newsPerTab := settings.NewsPerTab
	if newsPerTab <= 0 {
		newsPerTab = 5
	}

	c.JSON(http.StatusOK, gin.H{
		"color_palette":       palette,
		"custom_accent_color": customAccent,
		"custom_palettes":     customPalettes,
		"news_per_tab":        newsPerTab,
		"app_name":            settings.AppName,
		"app_icon":            settings.AppIcon,
	})
}

// GetDefaultGroupFromDB récupère le groupe par défaut depuis les settings
// Retourne nil si aucun groupe par défaut n'est configuré
func GetDefaultGroupFromDB(db *gorm.DB) *models.Group {
	var settings models.AppSettings
	if err := db.First(&settings).Error; err != nil {
		return nil
	}

	if settings.DefaultGroupID == nil {
		return nil
	}

	var group models.Group
	if err := db.First(&group, *settings.DefaultGroupID).Error; err != nil {
		return nil
	}

	return &group
}

// GetHeroMessages récupère tous les messages Hero
func (h *SettingsHandler) GetHeroMessages(c *gin.Context) {
	var messages []models.HeroMessage
	if err := h.DB.Order("created_at DESC").Find(&messages).Error; err != nil {
		apierror.Respond(c, http.StatusInternalServerError, "Failed to fetch hero messages")
		return
	}

	c.JSON(http.StatusOK, models.SuccessResponse{
		Message: "Hero messages retrieved successfully",
		Data:    messages,
	})
}

// CreateHeroMessage crée un nouveau message Hero
func (h *SettingsHandler) CreateHeroMessage(c *gin.Context) {
	var request models.HeroMessageRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		apierror.InvalidBody(c, err)
		return
	}

	isActive := true
	if request.IsActive != nil {
		isActive = *request.IsActive
	}

	message := models.HeroMessage{
		Content:  request.Content,
		Author:   request.Author,
		IsActive: isActive,
	}

	if err := h.DB.Create(&message).Error; err != nil {
		apierror.Respond(c, http.StatusInternalServerError, "Failed to create hero message")
		return
	}

	// Invalider le cache
	homeCache.InvalidateHeroMessages()

	c.JSON(http.StatusCreated, models.SuccessResponse{
		Message: "Hero message created successfully",
		Data:    message,
	})
}

// UpdateHeroMessage met à jour un message Hero existant
func (h *SettingsHandler) UpdateHeroMessage(c *gin.Context) {
	id := c.Param("id")
	var message models.HeroMessage
	if err := h.DB.First(&message, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			apierror.Respond(c, http.StatusNotFound, "Hero message not found")
		} else {
			apierror.Respond(c, http.StatusInternalServerError, "Failed to fetch hero message")
		}
		return
	}

	var request models.HeroMessageRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		apierror.InvalidBody(c, err)
		return
	}

	message.Content = request.Content
	message.Author = request.Author
	if request.IsActive != nil {
		message.IsActive = *request.IsActive
	}

	if err := h.DB.Save(&message).Error; err != nil {
		apierror.Respond(c, http.StatusInternalServerError, "Failed to update hero message")
		return
	}

	// Invalider le cache
	homeCache.InvalidateHeroMessages()

	c.JSON(http.StatusOK, models.SuccessResponse{
		Message: "Hero message updated successfully",
		Data:    message,
	})
}

// DeleteHeroMessage supprime un message Hero
func (h *SettingsHandler) DeleteHeroMessage(c *gin.Context) {
	id := c.Param("id")
	if err := h.DB.Delete(&models.HeroMessage{}, id).Error; err != nil {
		apierror.Respond(c, http.StatusInternalServerError, "Failed to delete hero message")
		return
	}

	// Invalider le cache
	homeCache.InvalidateHeroMessages()

	c.JSON(http.StatusOK, models.SuccessResponse{
		Message: "Hero message deleted successfully",
	})
}
