package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"executive-dashboard-qbr-go/internal/models"
	"executive-dashboard-qbr-go/internal/repository"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type ctxKey string

const (
	userCtxKey         ctxKey = "auth_user"
	targetClientIDKey  ctxKey = "target_client_id"
	targetClientObjKey ctxKey = "target_client_obj"
)

type JWTClaims struct {
	Sub            string `json:"sub"`
	Email          string `json:"email"`
	Username       string `json:"username"`
	Name           string `json:"name"`
	Role           string `json:"role"`
	AssignedClient string `json:"assignedClient"`
	Avatar         string `json:"avatar"`
	JTI            string `json:"jti"`
	jwt.RegisteredClaims
}

type DownloadTicket struct {
	Ticket     string
	User       models.User
	ClientID   string
	JobID      string
	ExportType string
	ExpiresAt  time.Time
}

type Service struct {
	store           *repository.Store
	mu              sync.RWMutex
	users           []models.User
	revokedJTIs     map[string]time.Time
	downloadTickets map[string]DownloadTicket
}

func NewService(store *repository.Store) *Service {
	s := &Service{
		store:           store,
		revokedJTIs:     make(map[string]time.Time),
		downloadTickets: make(map[string]DownloadTicket),
	}
	s.loadUsers()
	return s
}

func getJWTSecret() []byte {
	secret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if secret == "" {
		secret = "dev-jwt-secret-at-least-32-characters-long-for-testing"
	}
	return []byte(secret)
}

func (s *Service) loadUsers() {
	isProd := os.Getenv("NODE_ENV") == "production"
	allowDemo := os.Getenv("ALLOW_DEMO_ACCOUNTS") == "true"

	adminPass := os.Getenv("ADMIN_PASSWORD")
	if adminPass == "" {
		adminPass = "admin123"
	}

	users := []models.User{
		{
			ID:             "user-super-admin",
			Email:          "admin@portal.com",
			Username:       "admin",
			Password:       adminPass,
			Name:           "Super Admin",
			Role:           "admin",
			AssignedClient: "all",
			Avatar:         "👑",
		},
	}

	if os.Getenv("ENABLE_CLIENT_ACCOUNTS") != "false" {
		jflPass := os.Getenv("JFL_PASSWORD")
		if jflPass == "" && (!isProd || allowDemo) {
			jflPass = "jfl123"
		}
		mmtcPass := os.Getenv("MMTC_PASSWORD")
		if mmtcPass == "" && (!isProd || allowDemo) {
			mmtcPass = "mmtc123"
		}
		if jflPass != "" {
			users = append(users, models.User{
				ID:             "user-client-jfl",
				Email:          "jfl@portal.com",
				Username:       "jfl_user",
				Password:       jflPass,
				Name:           "JFL Portal User",
				Role:           "client_user",
				AssignedClient: "client-jfl",
				Avatar:         "🍔",
			})
		}
		if mmtcPass != "" {
			users = append(users, models.User{
				ID:             "user-client-mmtc",
				Email:          "mmtc@portal.com",
				Username:       "mmtc_user",
				Password:       mmtcPass,
				Name:           "MMTC Portal User",
				Role:           "client_user",
				AssignedClient: "client-mmtcpamp",
				Avatar:         "🏭",
			})
		}
	}

	usersFile := os.Getenv("USERS_DATA_PATH")
	if usersFile == "" {
		usersFile = filepath.Join(s.store.DataDir, "users.json")
	}
	if raw, err := os.ReadFile(usersFile); err == nil {
		var diskMap map[string]models.User
		if json.Unmarshal(raw, &diskMap) == nil {
			for i := range users {
				u := &users[i]
				if entry, ok := diskMap[u.ID]; ok {
					if entry.Password != "" {
						u.Password = entry.Password
					}
					u.MFAEnabled = entry.MFAEnabled
					u.MFASecret = entry.MFASecret
				}
			}
			for id, entry := range diskMap {
				exists := false
				for _, u := range users {
					if u.ID == id || (entry.Email != "" && strings.EqualFold(u.Email, entry.Email)) {
						exists = true
						break
					}
				}
				if !exists && (entry.Email != "" || entry.ID != "") {
					if entry.ID == "" {
						entry.ID = id
					}
					if entry.Role == "" {
						entry.Role = "client_user"
					}
					if entry.AssignedClient == "" {
						if entry.Role == "admin" {
							entry.AssignedClient = "all"
						} else {
							entry.AssignedClient = "client-jfl"
						}
					}
					users = append(users, entry)
				}
			}
		}
	}

	s.mu.Lock()
	s.users = users
	s.mu.Unlock()
}

func checkPassword(stored, provided string) bool {
	if stored == "" || provided == "" {
		return false
	}
	if strings.HasPrefix(stored, "$2a$") || strings.HasPrefix(stored, "$2b$") || strings.HasPrefix(stored, "$2y$") {
		return bcrypt.CompareHashAndPassword([]byte(stored), []byte(provided)) == nil
	}
	return stored == provided
}

func sanitizeUser(u models.User) models.User {
	u.Password = ""
	u.MFASecret = nil
	u.PendingMFASecret = nil
	return u
}

type LoginResponse struct {
	User      models.User `json:"user"`
	Token     string      `json:"token"`
	CreatedAt string      `json:"createdAt"`
	ExpiresAt string      `json:"expiresAt"`
}

func (s *Service) Authenticate(emailOrUser, password string) (*LoginResponse, error) {
	s.mu.RLock()
	users := s.users
	s.mu.RUnlock()

	ident := strings.ToLower(strings.TrimSpace(emailOrUser))
	var matched *models.User
	for i := range users {
		u := users[i]
		if strings.ToLower(u.Email) == ident || strings.ToLower(u.Username) == ident {
			if checkPassword(u.Password, password) {
				cp := u
				matched = &cp
			}
			break
		}
	}
	if matched == nil {
		return nil, errors.New("INVALID_CREDENTIALS")
	}

	now := time.Now().UTC()
	exp := now.Add(4 * time.Hour)
	jti := uuid.NewString()

	claims := JWTClaims{
		Sub:            matched.ID,
		Email:          matched.Email,
		Username:       matched.Username,
		Name:           matched.Name,
		Role:           matched.Role,
		AssignedClient: matched.AssignedClient,
		Avatar:         matched.Avatar,
		JTI:            jti,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   matched.ID,
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(getJWTSecret())
	if err != nil {
		return nil, err
	}

	return &LoginResponse{
		User:      sanitizeUser(*matched),
		Token:     signed,
		CreatedAt: now.Format(time.RFC3339),
		ExpiresAt: exp.Format(time.RFC3339),
	}, nil
}

func (s *Service) VerifyToken(authHeader string) (*models.User, string, error) {
	tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if tokenStr == "" {
		return nil, "", errors.New("UNAUTHORIZED")
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("INVALID_TOKEN")
		}
		return getJWTSecret(), nil
	})
	if err != nil || !parsed.Valid {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, "", errors.New("TOKEN_EXPIRED")
		}
		return nil, "", errors.New("INVALID_TOKEN")
	}

	claims, ok := parsed.Claims.(*JWTClaims)
	if !ok {
		return nil, "", errors.New("INVALID_TOKEN")
	}

	s.mu.RLock()
	expAt, isRevoked := s.revokedJTIs[claims.JTI]
	s.mu.RUnlock()
	if isRevoked && time.Now().UTC().Before(expAt) {
		return nil, "", errors.New("TOKEN_REVOKED")
	}

	return &models.User{
		ID:             claims.Sub,
		Email:          claims.Email,
		Username:       claims.Username,
		Name:           claims.Name,
		Role:           claims.Role,
		AssignedClient: claims.AssignedClient,
		Avatar:         claims.Avatar,
	}, claims.JTI, nil
}

func (s *Service) RevokeHeader(authHeader string) {
	_, jti, err := s.VerifyToken(authHeader)
	if err == nil && jti != "" {
		s.mu.Lock()
		s.revokedJTIs[jti] = time.Now().UTC().Add(4 * time.Hour)
		s.mu.Unlock()
	}
}

func (s *Service) GetDemoUsers() []models.User {
	if os.Getenv("NODE_ENV") == "production" && os.Getenv("ALLOW_DEMO_ACCOUNTS") != "true" {
		return []models.User{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, sanitizeUser(u))
	}
	return out
}

func (s *Service) CreateDownloadTicket(user models.User, clientID, jobID, exportType string) DownloadTicket {
	ticket := uuid.NewString()
	dt := DownloadTicket{
		Ticket:     ticket,
		User:       user,
		ClientID:   clientID,
		JobID:      jobID,
		ExportType: exportType,
		ExpiresAt:  time.Now().UTC().Add(60 * time.Second),
	}
	s.mu.Lock()
	s.downloadTickets[ticket] = dt
	s.mu.Unlock()
	return dt
}

func (s *Service) ConsumeDownloadTicket(ticket string) (DownloadTicket, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dt, ok := s.downloadTickets[ticket]
	if !ok {
		return DownloadTicket{}, false
	}
	delete(s.downloadTickets, ticket)
	if time.Now().UTC().After(dt.ExpiresAt) {
		return DownloadTicket{}, false
	}
	return dt, true
}

func (s *Service) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			writeJSONError(w, http.StatusUnauthorized, "Authorization required — please log in.", "UNAUTHORIZED")
			return
		}
		user, _, err := s.VerifyToken(authHeader)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "Invalid or expired authentication token.", err.Error())
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Service) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := UserFromContext(r.Context())
		if user == nil || user.Role != "admin" {
			writeJSONError(w, http.StatusForbidden, "Admin access required.", "ADMIN_ACCESS_REQUIRED")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireClientAccess enforces fail-closed JFL/MMTC multi-tenant isolation.
func (s *Service) RequireClientAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawClientID := r.URL.Query().Get("clientId")
		if rawClientID == "" {
			rawClientID = r.Header.Get("X-Client-Id")
		}
		if strings.TrimSpace(rawClientID) == "" {
			writeJSONError(w, http.StatusBadRequest, "Customer identifier (clientId) is required.", "MISSING_CLIENT_ID")
			return
		}
		canonical := repository.ResolveCanonicalClientID(rawClientID)
		client := s.store.GetClientByID(canonical)
		if client == nil {
			writeJSONError(w, http.StatusNotFound, "Unknown customer '"+rawClientID+"'.", "UNKNOWN_CLIENT")
			return
		}

		user := UserFromContext(r.Context())
		if user == nil {
			writeJSONError(w, http.StatusUnauthorized, "Authorization required — please log in.", "UNAUTHORIZED")
			return
		}
		if user.Role == "admin" && user.AssignedClient == "all" {
			ctx := context.WithValue(r.Context(), targetClientIDKey, canonical)
			ctx = context.WithValue(ctx, targetClientObjKey, client)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if user.Role == "client_user" {
			assigned := repository.ResolveCanonicalClientID(user.AssignedClient)
			if assigned != canonical {
				writeJSONError(w, http.StatusForbidden, "Forbidden: You are not authorized to access customer '"+client.Name+"'.", "CUSTOMER_ACCESS_FORBIDDEN")
				return
			}
			ctx := context.WithValue(r.Context(), targetClientIDKey, canonical)
			ctx = context.WithValue(ctx, targetClientObjKey, client)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		writeJSONError(w, http.StatusForbidden, "Forbidden: Access denied.", "ACCESS_DENIED")
	})
}

func UserFromContext(ctx context.Context) *models.User {
	if u, ok := ctx.Value(userCtxKey).(*models.User); ok {
		return u
	}
	return nil
}

func TargetClientFromContext(ctx context.Context) (string, *models.ClientTenant) {
	id, _ := ctx.Value(targetClientIDKey).(string)
	obj, _ := ctx.Value(targetClientObjKey).(*models.ClientTenant)
	return id, obj
}

func writeJSONError(w http.ResponseWriter, status int, msg, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "code": code})
}
