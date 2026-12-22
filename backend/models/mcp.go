package models

import "time"

// MCPClient est une application (assistant IA) enregistrée auprès du serveur MCP.
// Elle ne donne aucun accès par elle-même : il faut l'accord d'un compte (MCPConnection).
type MCPClient struct {
	ID           string    `json:"id" gorm:"primaryKey"`
	Name         string    `json:"name"`
	RedirectURIs []string  `json:"redirect_uris" gorm:"column:redirect_uris;serializer:json"`
	CreatedAt    time.Time `json:"created_at"`
}

// TableName : nom de table fixé, indépendant des règles de pluriel de GORM.
func (MCPClient) TableName() string { return "mcp_clients" }

// MCPAuthCode est un code d'autorisation à usage unique, échangé contre des jetons.
type MCPAuthCode struct {
	CodeHash      string `gorm:"primaryKey"`
	ClientID      string
	UserID        uint
	RedirectURI   string `gorm:"column:redirect_uri"`
	CodeChallenge string
	ExpiresAt     time.Time
}

func (MCPAuthCode) TableName() string { return "mcp_auth_codes" }

// MCPConnection est l'accès accordé par un compte à une application. Les droits ne sont pas
// copiés ici : ce sont, à chaque appel, ceux du compte.
type MCPConnection struct {
	ID                  uint       `json:"id" gorm:"primaryKey"`
	ClientID            string     `json:"-"`
	Client              MCPClient  `json:"-" gorm:"foreignKey:ClientID"`
	UserID              uint       `json:"-"`
	User                User       `json:"-" gorm:"foreignKey:UserID"`
	AccessHash          string     `json:"-"`
	AccessExpiresAt     time.Time  `json:"-"`
	RefreshHash         string     `json:"-"`
	RefreshExpiresAt    time.Time  `json:"-"`
	PreviousRefreshHash string     `json:"-"`
	RefreshedAt         time.Time  `json:"-"`
	LastUsedAt          *time.Time `json:"last_used_at"`
	CreatedAt           time.Time  `json:"created_at"`
}

func (MCPConnection) TableName() string { return "mcp_connections" }
