package models

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// User représente un utilisateur du système
type User struct {
	ID          uint           `json:"id" gorm:"primaryKey"`
	Username    string         `json:"username" gorm:"unique;not null"`
	Email       string         `json:"email" gorm:"unique;not null"`
	Password    string         `json:"-"` // Nullable pour les users SSO
	FirstName   string         `json:"first_name"`
	LastName    string         `json:"last_name"`
	Role        string         `json:"role" gorm:"default:'user'"` // admin, editor, user
	IsActive    bool           `json:"is_active" gorm:"default:true"`
	SSOProvider string         `json:"sso_provider,omitempty"` // authentik, azure, etc.
	SSOID       string         `json:"sso_id,omitempty"`       // ID utilisateur externe
	LastLogin   *time.Time     `json:"last_login"`             // Dernière connexion
	AvatarURL   string         `json:"avatar_url,omitempty"`   // URL de l'avatar (stocké localement ou externe)
	Phone       string         `json:"phone,omitempty"`        // Numéro de téléphone
	Department  string         `json:"department,omitempty"`   // Département
	JobTitle    string         `json:"job_title,omitempty"`    // Titre du poste
	Location    string         `json:"location,omitempty"`     // Localisation
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`

	// Relations
	Groups      []Group       `json:"groups,omitempty" gorm:"many2many:user_groups;"`
	Favorites   []Application `json:"favorites,omitempty" gorm:"many2many:user_favorites;"`
	AccessRoles []AccessRole  `json:"access_roles,omitempty" gorm:"many2many:user_access_roles;"` // Rôles attribués par l'administrateur

	// Champ calculé (non stocké en base)
	// Permissions effectives {permission: portée}, union des rôles attribués (vide pour l'admin : il a tout)
	Permissions map[string]string `json:"permissions,omitempty" gorm:"-"`
	// Groupes couverts par chaque permission de portée « ses groupes » {permission: groupes}
	PermissionGroups map[string][]uint `json:"permission_groups,omitempty" gorm:"-"`
	// Groupes où le compte est membre par le trombinoscope (user_groups.source = 'directory') :
	// l'admin ne les retire pas à la main, la synchronisation les gère
	DirectoryGroupIDs []uint `json:"directory_group_ids,omitempty" gorm:"-"`
}

// Group représente un groupe d'utilisateurs
type Group struct {
	ID          uint   `json:"id" gorm:"primaryKey"`
	Name        string `json:"name" gorm:"unique;not null"`
	Description string `json:"description"`
	Color       string `json:"color" gorm:"default:'#3B82F6'"` // Couleur pour l'affichage
	IsActive    bool   `json:"is_active" gorm:"default:true"`
	// ParentID : groupe parent (voir group_tree.go) ; nil pour un groupe racine
	ParentID  *uint          `json:"parent_id" gorm:"index"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
	// IsDefault : groupe par défaut, qui réunit tout le monde (calculé, voir EveryoneGroupID)
	IsDefault bool `json:"is_default,omitempty" gorm:"-"`
	// Entité du trombinoscope liée (calculé, liste des groupes de l'admin)
	OrgUnitID   *uint  `json:"org_unit_id,omitempty" gorm:"-"`
	OrgUnitName string `json:"org_unit_name,omitempty" gorm:"-"`

	// Relations
	Users     []User     `json:"users,omitempty" gorm:"many2many:user_groups;"`
	AppGroups []AppGroup `json:"app_groups,omitempty" gorm:"many2many:group_app_groups;"`
}

// AppGroup représente un groupe d'applications
type AppGroup struct {
	ID          uint           `json:"id" gorm:"primaryKey"`
	Name        string         `json:"name" gorm:"unique;not null"`
	Description string         `json:"description"`
	Color       string         `json:"color" gorm:"default:'#10B981'"`      // Couleur pour l'affichage
	Icon        string         `json:"icon" gorm:"default:'lucide:folder'"` // Icône Iconify
	Order       int            `json:"order" gorm:"default:0"`
	IsActive    bool           `json:"is_active" gorm:"default:true"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`

	// Relations
	Applications []Application `json:"applications,omitempty"`
	Groups       []Group       `json:"groups,omitempty" gorm:"many2many:group_app_groups;"`
	OwnerGroupID *uint         `json:"owner_group_id"`                                       // Groupe propriétaire (pour AppGroups privés)
	OwnerGroup   *Group        `json:"owner_group,omitempty" gorm:"foreignKey:OwnerGroupID"` // Relation avec le groupe propriétaire
	IsPrivate    bool          `json:"is_private" gorm:"default:false"`                      // Flag pour AppGroups privés
}

// Application représente une application dans le portail
type Application struct {
	ID           uint   `json:"id" gorm:"primaryKey"`
	Name         string `json:"name" gorm:"not null"`
	Description  string `json:"description"`
	URL          string `json:"url" gorm:"not null"`
	Icon         string `json:"icon" gorm:"default:'lucide:app-window'"` // Icône Iconify
	Color        string `json:"color" gorm:"default:'#6366F1'"`          // Couleur pour l'affichage
	Order        int    `json:"order" gorm:"default:0"`
	IsActive     bool   `json:"is_active" gorm:"default:true"`
	OpenInNewTab bool   `json:"open_in_new_tab" gorm:"default:true"`
	// Note courte de l'admin affichée sur la tuile (ex. « Maintenance jeudi 18 h »),
	// jusqu'à AdminNoteUntil si renseignée. Voir NormalizeAdminNote.
	AdminNote      string         `json:"admin_note" gorm:"size:140"`
	AdminNoteUntil *time.Time     `json:"admin_note_until"`
	AppGroupID     uint           `json:"app_group_id"`
	CreatedByID    *uint          `json:"created_by_id"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`

	// Relations
	AppGroup  *AppGroup `json:"app_group,omitempty"`
	CreatedBy *User     `json:"created_by,omitempty" gorm:"foreignKey:CreatedByID"`
}

// JWT Claims structure
type Claims struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Email    string `json:"email"`
}

// Request/Response structures
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	Timezone string `json:"timezone"`
}

type LoginResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
	User         User   `json:"user"`
}

type RegisterRequest struct {
	Username  string `json:"username" binding:"required,min=3,max=30,alphanum"`
	Email     string `json:"email" binding:"required,email,max=100"`
	Password  string `json:"password" binding:"required,min=8,max=128"`
	FirstName string `json:"first_name" binding:"max=50"`
	LastName  string `json:"last_name" binding:"max=50"`
}

// ErrorResponse est l'unique corps de réponse d'erreur de l'API (voir le paquet
// apierror) : `error` est un message lisible, affichable tel quel ; `code` est
// un identifiant stable (« not_found », « comments_disabled »…) pour les
// clients qui veulent réagir à un cas précis ou traduire le message.
type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

type SuccessResponse struct {
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type PaginatedResponse struct {
	Data       interface{} `json:"data"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
}

// Dashboard response
type DashboardResponse struct {
	AppGroups []AppGroupWithApps `json:"app_groups"`
	Stats     DashboardStats     `json:"stats"`
}

type AppGroupWithApps struct {
	AppGroup
	Applications []Application `json:"applications"`
}

type DashboardStats struct {
	TotalAppGroups    int64 `json:"total_app_groups"`
	TotalApplications int64 `json:"total_applications"`
	TotalUsers        int64 `json:"total_users"`
	TotalGroups       int64 `json:"total_groups"`
}

// Media represents uploaded media files (images, documents, videos)
type Media struct {
	ID           uint           `json:"id" gorm:"primaryKey"`
	Filename     string         `json:"filename" gorm:"not null"`            // Original filename
	StoragePath  string         `json:"storage_path" gorm:"not null;unique"` // Path on disk or S3 key
	URL          string         `json:"url" gorm:"not null"`                 // Public URL to access the file
	MimeType     string         `json:"mime_type" gorm:"not null"`           // image/jpeg, application/pdf, etc.
	FileSize     int64          `json:"file_size" gorm:"not null"`           // Size in bytes
	Width        *int           `json:"width,omitempty"`                     // Image width (if image)
	Height       *int           `json:"height,omitempty"`                    // Image height (if image)
	ThumbnailURL string         `json:"thumbnail_url,omitempty"`             // Thumbnail for images/videos
	StorageType  string         `json:"storage_type" gorm:"default:'local'"` // local, s3, minio
	UploadedBy   uint           `json:"uploaded_by"`                         // User who uploaded
	UsageCount   int            `json:"usage_count" gorm:"default:0"`        // Track how many times it's used
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`

	// Relations
	Uploader User `json:"uploader,omitempty" gorm:"foreignKey:UploadedBy"`
}

// MediaType returns a user-friendly media type category
func (m *Media) MediaType() string {
	switch {
	case strings.HasPrefix(m.MimeType, "image/"):
		return "image"
	case strings.HasPrefix(m.MimeType, "video/"):
		return "video"
	case m.MimeType == "application/pdf":
		return "pdf"
	case strings.Contains(m.MimeType, "word") || strings.Contains(m.MimeType, "document"):
		return "document"
	case strings.Contains(m.MimeType, "sheet") || strings.Contains(m.MimeType, "excel"):
		return "spreadsheet"
	case strings.Contains(m.MimeType, "presentation") || strings.Contains(m.MimeType, "powerpoint"):
		return "presentation"
	default:
		return "file"
	}
}

// AppSettings représente les paramètres de configuration de l'application
type AppSettings struct {
	ID                uint   `json:"id" gorm:"primaryKey"`
	AppName           string `json:"app_name" gorm:"default:'Airboard'"`
	AppIcon           string `json:"app_icon" gorm:"default:'lucide:layout-dashboard'"`
	DashboardTitle    string `json:"dashboard_title" gorm:"default:'Dashboard'"`
	WelcomeMessage    string `json:"welcome_message" gorm:"default:'Welcome to your application portal'"`     // Message pour la page Dashboard
	HomePageMessage   string `json:"home_page_message" gorm:"default:'Discover your personalized workspace'"` // Message pour la page d'accueil
	SignupEnabled     bool   `json:"signup_enabled" gorm:"default:true"`                                      // Activer/désactiver l'inscription
	DefaultGroupID    *uint  `json:"default_group_id" gorm:"default:null"`
	HeroImageURL      string `json:"hero_image_url" gorm:"default:''"`                   // URL de l'image de fond du hero (vide = gradient par défaut)
	HeroImageURLDark  string `json:"hero_image_url_dark" gorm:"default:''"`              // URL de l'image de fond du hero en mode sombre (vide = utilise hero_image_url)
	HeroImagePosition string `json:"hero_image_position" gorm:"default:'center center'"` // Position CSS background-position
	ColorPalette      string `json:"color_palette" gorm:"default:'claude'"`              // Palette de couleurs de l'interface
	CustomAccentColor string `json:"custom_accent_color" gorm:"default:'#d97757'"`       // Couleur accent personnalisée (legacy)
	CustomPalettes    string `json:"custom_palettes" gorm:"type:text;default:'[]'"`      // Palettes personnalisées (JSON)
	NewsPerTab        int    `json:"news_per_tab" gorm:"default:5"`                      // Nombre d'articles par onglet sur la home
	// Domaines e-mail autorisés à se connecter et à créer un compte (« a.ma, *.b.ma ») ; vide : tous
	AllowedEmailDomains string `json:"allowed_email_domains" gorm:"type:text;default:''"`
	// MCPEnabled : des assistants IA peuvent se connecter au serveur MCP (/mcp)
	MCPEnabled bool      `json:"mcp_enabled" gorm:"column:mcp_enabled;default:false"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// AppSettingsRequest pour les requêtes de mise à jour
type AppSettingsRequest struct {
	AppName           string `json:"app_name" binding:"required,min=1"`
	AppIcon           string `json:"app_icon" binding:"required"`
	DashboardTitle    string `json:"dashboard_title" binding:"required,min=1"`
	WelcomeMessage    string `json:"welcome_message" binding:"required,min=1"` // Message pour Dashboard
	HomePageMessage   string `json:"home_page_message"`                        // Message pour page d'accueil (optionnel)
	SignupEnabled     *bool  `json:"signup_enabled"`                           // Activer/désactiver l'inscription
	DefaultGroupID    *uint  `json:"default_group_id"`
	HeroImageURL      string `json:"hero_image_url"`      // URL de l'image de fond du hero (optionnel)
	HeroImageURLDark  string `json:"hero_image_url_dark"` // URL de l'image en mode sombre (optionnel)
	HeroImagePosition string `json:"hero_image_position"` // Position CSS background-position (optionnel)
	ColorPalette      string `json:"color_palette"`       // Palette de couleurs (optionnel)
	CustomAccentColor string `json:"custom_accent_color"` // Couleur accent personnalisée (optionnel)
	CustomPalettes    string `json:"custom_palettes"`     // Palettes personnalisées JSON (optionnel)
	NewsPerTab        int    `json:"news_per_tab"`        // Nombre d'articles par onglet (optionnel)
	// Domaines e-mail autorisés (optionnel : absent, la liste ne change pas ; "" : tous)
	AllowedEmailDomains *string `json:"allowed_email_domains"`
	// Connexion d'assistants IA (optionnel : absent, le réglage ne change pas)
	MCPEnabled *bool `json:"mcp_enabled"`
}

// ChangePasswordRequest pour les changements de mot de passe
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=8,max=128"`
}

// UpdateProfileRequest pour les mises à jour du profil utilisateur
type UpdateProfileRequest struct {
	FirstName  string `json:"first_name" binding:"max=50"`
	LastName   string `json:"last_name" binding:"max=50"`
	Phone      string `json:"phone" binding:"max=20"`
	Department string `json:"department" binding:"max=100"`
	JobTitle   string `json:"job_title" binding:"max=100"`
	Location   string `json:"location" binding:"max=100"`
}

// OAuthProvider représente un fournisseur OAuth (Google, Microsoft, etc.)
type OAuthProvider struct {
	ID           uint      `json:"id" gorm:"primaryKey"`
	ProviderName string    `json:"provider_name" gorm:"unique;not null"` // google, microsoft
	DisplayName  string    `json:"display_name" gorm:"not null"`         // "Google", "Microsoft"
	Icon         string    `json:"icon" gorm:"default:'lucide:log-in'"`  // Icône Iconify
	IsEnabled    bool      `json:"is_enabled" gorm:"default:false"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"-"` // Ne jamais exposer dans le JSON
	RedirectURI  string    `json:"redirect_uri"`
	AuthURL      string    `json:"auth_url"`      // URL d'autorisation OAuth
	TokenURL     string    `json:"token_url"`     // URL d'échange de token
	UserInfoURL  string    `json:"user_info_url"` // URL pour récupérer les infos utilisateur
	Scopes       string    `json:"scopes"`        // Scopes OAuth séparés par des espaces
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// OAuthProviderRequest pour les requêtes de mise à jour
type OAuthProviderRequest struct {
	ProviderName string `json:"provider_name" binding:"required"`
	DisplayName  string `json:"display_name" binding:"required"`
	Icon         string `json:"icon"`
	IsEnabled    bool   `json:"is_enabled"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RedirectURI  string `json:"redirect_uri"`
	AuthURL      string `json:"auth_url"`
	TokenURL     string `json:"token_url"`
	UserInfoURL  string `json:"user_info_url"`
	Scopes       string `json:"scopes"`
}

// OAuthProviderPublic pour l'affichage public (sans secrets)
type OAuthProviderPublic struct {
	ID           uint   `json:"id"`
	ProviderName string `json:"provider_name"`
	DisplayName  string `json:"display_name"`
	Icon         string `json:"icon"`
	IsEnabled    bool   `json:"is_enabled"`
	RedirectURI  string `json:"redirect_uri"`
}

// ApplicationClick représente un clic sur une application pour les analytics
type ApplicationClick struct {
	ID            uint      `json:"id" gorm:"primaryKey"`
	UserID        uint      `json:"user_id"`
	ApplicationID uint      `json:"application_id"`
	ClickedAt     time.Time `json:"clicked_at"`

	// Relations
	User        User        `json:"user,omitempty"`
	Application Application `json:"application,omitempty"`
}

// Analytics response structures
type ApplicationStats struct {
	ApplicationID   uint   `json:"application_id"`
	ApplicationName string `json:"application_name"`
	Icon            string `json:"icon"`
	Color           string `json:"color"`
	ClickCount      int64  `json:"click_count"`
	UniqueUsers     int64  `json:"unique_users"`
}

type UserStats struct {
	UserID       uint   `json:"user_id"`
	Username     string `json:"username"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	ClickCount   int64  `json:"click_count"`
	UniqueApps   int64  `json:"unique_apps"`
	LastActivity string `json:"last_activity"`
}

type DailyStats struct {
	Date        string `json:"date"`
	ClickCount  int64  `json:"click_count"`
	UniqueUsers int64  `json:"unique_users"`
}

type HourlyStats struct {
	Hour       int   `json:"hour"`
	ClickCount int64 `json:"click_count"`
}

type AnalyticsDashboard struct {
	TotalClicks      int64              `json:"total_clicks"`
	TotalUniqueUsers int64              `json:"total_unique_users"`
	TotalActiveUsers int64              `json:"total_active_users"` // Total registered users
	TopApplications  []ApplicationStats `json:"top_applications"`
	TopUsers         []UserStats        `json:"top_users"`
	DailyActivity    []DailyStats       `json:"daily_activity"`
	HourlyActivity   []HourlyStats      `json:"hourly_activity"`
	ClicksLast7Days  int64              `json:"clicks_last_7_days"`
	ClicksLast30Days int64              `json:"clicks_last_30_days"`
	ClicksGrowth     float64            `json:"clicks_growth"` // % growth vs previous 30 days
	UsersGrowth      float64            `json:"users_growth"`  // % growth vs previous 30 days
}

// Announcement représente une annonce/actualité affichée sur le dashboard
type Announcement struct {
	ID        uint           `json:"id" gorm:"primaryKey"`
	Title     string         `json:"title" gorm:"not null"`
	Content   string         `json:"content" gorm:"type:text"`
	Type      string         `json:"type" gorm:"default:'info'"` // info, warning, success, error
	Priority  int            `json:"priority" gorm:"default:0"`  // Plus élevé = plus important
	IsActive  bool           `json:"is_active" gorm:"default:true"`
	StartDate *time.Time     `json:"start_date"` // Date de début d'affichage (optionnel)
	EndDate   *time.Time     `json:"end_date"`   // Date de fin d'affichage (optionnel)
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

// AnnouncementRequest pour les requêtes de création/mise à jour
type AnnouncementRequest struct {
	Title     string     `json:"title" binding:"required,min=1"`
	Content   string     `json:"content"`
	Type      string     `json:"type" binding:"required,oneof=info warning success error"`
	Priority  int        `json:"priority"`
	IsActive  bool       `json:"is_active"`
	StartDate *time.Time `json:"start_date"`
	EndDate   *time.Time `json:"end_date"`
}

// Notification représente une notification in-app pour un utilisateur
type Notification struct {
	ID        uint           `json:"id" gorm:"primaryKey"`
	UserID    uint           `json:"user_id" gorm:"not null;index"`
	Type      string         `json:"type" gorm:"not null"` // system, news, announcement, event, comment, reaction
	Category  string         `json:"category"`             // login, role_change, access_granted, access_revoked, new_article, etc.
	Title     string         `json:"title" gorm:"not null"`
	Message   string         `json:"message" gorm:"type:text"`
	Icon      string         `json:"icon" gorm:"default:'lucide:bell'"` // Icône Iconify
	Color     string         `json:"color" gorm:"default:'#3B82F6'"`    // Couleur pour l'affichage
	IsRead    bool           `json:"is_read" gorm:"default:false;index"`
	Priority  int            `json:"priority" gorm:"default:0"` // 0=normal, 1=important, 2=urgent
	ActionURL string         `json:"action_url"`                // URL de redirection au clic
	Metadata  string         `json:"metadata" gorm:"type:jsonb"`
	CreatedAt time.Time      `json:"created_at" gorm:"index"`
	ReadAt    *time.Time     `json:"read_at"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`

	// Relations
	User User `json:"user,omitempty"`
}

// NotificationRequest pour les requêtes de création/mise à jour
type NotificationRequest struct {
	UserID    uint   `json:"user_id"`
	Type      string `json:"type" binding:"required"`
	Category  string `json:"category"`
	Title     string `json:"title" binding:"required,min=1"`
	Message   string `json:"message"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	Priority  int    `json:"priority"`
	ActionURL string `json:"action_url"`
	Metadata  string `json:"metadata"`
}

// NotificationStats pour les statistiques de notifications
type NotificationStats struct {
	TotalNotifications int64 `json:"total_notifications"`
	UnreadCount        int64 `json:"unread_count"`
	ReadCount          int64 `json:"read_count"`
}

// HeroMessage représente un message dynamique affiché sur la page d'accueil
type HeroMessage struct {
	ID        uint           `json:"id" gorm:"primaryKey"`
	Content   string         `json:"content" gorm:"not null"`
	Author    string         `json:"author"` // Source optionnelle de la citation/hadith
	IsActive  bool           `json:"is_active" gorm:"default:true"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

// HeroMessageRequest pour les requêtes de création/mise à jour
type HeroMessageRequest struct {
	Content  string `json:"content" binding:"required,min=1"`
	Author   string `json:"author"`
	IsActive *bool  `json:"is_active"`
}

// Chatbot représente un chatbot n8n intégré dans le portail
type Chatbot struct {
	ID              uint           `json:"id" gorm:"primaryKey"`
	Name            string         `json:"name" gorm:"not null"`
	Description     string         `json:"description"`
	WebhookURL      string         `json:"webhook_url" gorm:"not null"`
	Icon            string         `json:"icon" gorm:"default:'lucide:bot'"`
	Color           string         `json:"color" gorm:"default:'#4f46e5'"`         // Couleur principale du widget
	WelcomeTitle    string         `json:"welcome_title"`                          // Titre de l'écran d'accueil
	WelcomeSubtitle string         `json:"welcome_subtitle"`                       // Sous-titre de l'écran d'accueil
	HideHeader      bool           `json:"hide_header" gorm:"default:false"`       // Masquer totalement l'en-tête n8n
	ShowAvatarIntro bool           `json:"show_avatar_intro" gorm:"default:false"` // Afficher un avatar animé de bienvenue
	IsActive        bool           `json:"is_active" gorm:"default:true"`
	InitialMessages string         `json:"initial_messages" gorm:"type:text;default:'[]'"` // JSON array string
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `json:"-" gorm:"index"`
}

// ChatbotRequest pour les requêtes de création/mise à jour
type ChatbotRequest struct {
	Name            string `json:"name" binding:"required,min=1"`
	Description     string `json:"description"`
	WebhookURL      string `json:"webhook_url" binding:"required,min=1"`
	Icon            string `json:"icon"`
	Color           string `json:"color"`
	WelcomeTitle    string `json:"welcome_title"`
	WelcomeSubtitle string `json:"welcome_subtitle"`
	HideHeader      *bool  `json:"hide_header"`
	ShowAvatarIntro *bool  `json:"show_avatar_intro"`
	IsActive        *bool  `json:"is_active"`
	InitialMessages string `json:"initial_messages"` // raw JSON array string
}
