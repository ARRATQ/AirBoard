package config

import (
	"airboard/utils"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Database DatabaseConfig
	JWT      JWTConfig
	Server   ServerConfig
	SSO      SSOConfig
	Storage  StorageConfig
	Security SecurityConfig
}

type SecurityConfig struct {
	BcryptCost int // Coût de hashage bcrypt (recommandé: 12 ou plus)
	// AllowedEmailDomains limite la connexion et la création de comptes aux adresses
	// de ces domaines (ALLOWED_EMAIL_DOMAINS). Vide : aucun filtre.
	AllowedEmailDomains []string
}

type DatabaseConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

type JWTConfig struct {
	Secret                string
	TokenExpirationHours  int
	RefreshExpirationDays int
}

type ServerConfig struct {
	Port          string
	Mode          string // debug, release
	Origins       []string
	PublicURL     string // URL publique de l'application (ex: https://tools.marocpme.gov.ma)
	SignupEnabled bool   // Activer/désactiver l'inscription
}

type SSOConfig struct {
	Enabled       bool
	AutoProvision bool
	DefaultRole   string
	DefaultGroup  string
	GroupMapping  map[string]string // map[AuthentikGroup]AirboardGroup
	AdminGroups   []string          // Groupes Authentik qui ont le rôle admin
	// ProxySecret doit être envoyé par le reverse proxy (NPM) dans le header
	// X-Airboard-Proxy-Secret. Sans lui, les headers X-authentik-* sont ignorés.
	ProxySecret string
}

type StorageConfig struct {
	Type      string // local, s3, minio
	UploadDir string // For local storage
	BaseURL   string // Base URL for serving files
	// S3/MinIO config (for future use)
	S3Bucket    string
	S3Region    string
	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string
}

func LoadConfig() *Config {
	// Charger le fichier .env si présent
	if err := godotenv.Load(); err != nil {
		log.Println("Aucun fichier .env trouvé, utilisation des variables d'environnement")
	}

	// Configuration base de données
	dbPort, err := strconv.Atoi(getEnv("DB_PORT", "5432"))
	if err != nil {
		dbPort = 5432
	}

	// Configuration JWT
	tokenExp, err := strconv.Atoi(getEnv("JWT_TOKEN_EXPIRATION_HOURS", "2"))
	if err != nil {
		tokenExp = 2
	}

	refreshExp, err := strconv.Atoi(getEnv("JWT_REFRESH_EXPIRATION_DAYS", "1"))
	if err != nil {
		refreshExp = 1
	}

	// Configuration sécurité d'authentification
	authSecurity := utils.NewAuthSecurityManager()

	// Générer ou valider le secret JWT
	jwtSecret := getEnv("JWT_SECRET", "")
	if jwtSecret == "" {
		// Générer un secret sécurisé par défaut
		generatedSecret, err := authSecurity.GenerateSecureSecret()
		if err != nil {
			log.Fatalf("❌ Impossible de générer un secret JWT: %v - définissez JWT_SECRET", err)
		} else {
			jwtSecret = generatedSecret
			log.Printf("✅ Secret JWT sécurisé généré automatiquement (512 bits)")
		}
		log.Printf("⚠️ IMPORTANT: JWT_SECRET non défini - le secret change à chaque redémarrage!")
		log.Printf("⚠️ Les tokens OAuth email et sessions JWT seront invalidés au prochain redémarrage.")
		log.Printf("⚠️ Définissez JWT_SECRET dans vos variables d'environnement pour persister le chiffrement.")
	} else if isPublicDefaultJWTSecret(jwtSecret) {
		// SECURITY: ces valeurs ont été publiées dans le dépôt ; n'importe qui pourrait forger un token admin.
		log.Fatalf("❌ JWT_SECRET utilise une valeur par défaut publique. Générez-en une avec: openssl rand -base64 48")
	} else {
		// Valider le secret JWT fourni - avertir mais NE PAS remplacer
		// Remplacer le secret casserait le chiffrement des données stockées (OAuth tokens, etc.)
		if err := authSecurity.ValidateJWTSecret(jwtSecret); err != nil {
			log.Printf("⚠️ Secret JWT faible détecté: %v", err)
			log.Printf("⚠️ Recommandation: utilisez JWT_SECRET avec au moins 32 caractères et haute entropie")
			log.Printf("⚠️ Le secret actuel est conservé pour préserver le chiffrement des données existantes")
		}
	}

	// Configuration SSO
	ssoEnabled := getEnv("SSO_ENABLED", "false") == "true"
	ssoAutoProvision := getEnv("SSO_AUTO_PROVISION", "true") == "true"

	// Configuration Signup
	signupEnabled := getEnv("SIGNUP_ENABLED", "true") == "true"

	// Parse admin groups (comma-separated)
	adminGroups := []string{}
	if adminGroupsStr := getEnv("SSO_ADMIN_GROUPS", "airboard-admins"); adminGroupsStr != "" {
		for _, group := range splitAndTrim(adminGroupsStr, ",") {
			adminGroups = append(adminGroups, group)
		}
	}

	// Configuration Security - Bcrypt cost
	bcryptCost, err := strconv.Atoi(getEnv("BCRYPT_COST", "12"))
	if err != nil || bcryptCost < 10 || bcryptCost > 31 {
		bcryptCost = 12 // Valeur par défaut sécurisée (OWASP recommandation 2025)
		log.Printf("⚠️ BCRYPT_COST invalide, utilisation de la valeur par défaut: 12")
	}
	if bcryptCost < 12 {
		log.Printf("⚠️ BCRYPT_COST=%d est faible. Recommandation OWASP 2025: minimum 12", bcryptCost)
	}

	return &Config{
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     dbPort,
			User:     getEnv("DB_USER", "airboard"),
			Password: getEnv("DB_PASSWORD", "airboard123"),
			DBName:   getEnv("DB_NAME", "airboard"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		JWT: JWTConfig{
			Secret:                jwtSecret,
			TokenExpirationHours:  tokenExp,
			RefreshExpirationDays: refreshExp,
		},
		Server: ServerConfig{
			Port:          getEnv("PORT", "8080"),
			Mode:          getEnv("GIN_MODE", "debug"),
			PublicURL:     getEnv("PUBLIC_URL", "http://localhost:80"),
			SignupEnabled: signupEnabled,
			Origins: []string{
				getEnv("FRONTEND_URL", "http://localhost:3000"),
				"http://localhost:3001", // Vite dev server (fallback)
				"http://localhost:5173", // Vite dev server
				"http://localhost:8080", // Swagger
			},
		},
		SSO: SSOConfig{
			Enabled:       ssoEnabled,
			AutoProvision: ssoAutoProvision,
			DefaultRole:   getEnv("SSO_DEFAULT_ROLE", "user"),
			DefaultGroup:  getEnv("SSO_DEFAULT_GROUP", "Common"),
			GroupMapping:  make(map[string]string), // Sera peuplé par les groupes Authentik
			AdminGroups:   adminGroups,
			ProxySecret:   getEnv("SSO_PROXY_SECRET", ""),
		},
		Storage: StorageConfig{
			Type:        getEnv("STORAGE_TYPE", "local"),
			UploadDir:   getEnv("UPLOAD_DIR", "./uploads"),
			BaseURL:     getEnv("PUBLIC_URL", "http://localhost:80"),
			S3Bucket:    getEnv("S3_BUCKET", ""),
			S3Region:    getEnv("S3_REGION", ""),
			S3Endpoint:  getEnv("S3_ENDPOINT", ""),
			S3AccessKey: getEnv("S3_ACCESS_KEY", ""),
			S3SecretKey: getEnv("S3_SECRET_KEY", ""),
		},
		Security: SecurityConfig{
			BcryptCost:          bcryptCost,
			AllowedEmailDomains: parseEmailDomains(getEnv("ALLOWED_EMAIL_DOMAINS", "")),
		},
	}
}

func (c *Config) GetDSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Database.Host,
		c.Database.Port,
		c.Database.User,
		c.Database.Password,
		c.Database.DBName,
		c.Database.SSLMode,
	)
}

// publicDefaultJWTSecrets lists secrets that were committed to the repository
// as defaults. Anyone can read them, so they must never sign tokens.
var publicDefaultJWTSecrets = []string{
	"airboard-super-secret-key-2024",
	"airboard-super-secret-key-2024-unsafe-default",
	"your-super-secret-jwt-key-change-in-production",
}

func isPublicDefaultJWTSecret(secret string) bool {
	for _, s := range publicDefaultJWTSecrets {
		if secret == s {
			return true
		}
	}
	return false
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func splitAndTrim(s, sep string) []string {
	var result []string
	for _, item := range strings.Split(s, sep) {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
