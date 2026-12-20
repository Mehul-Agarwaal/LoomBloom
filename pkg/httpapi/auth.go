package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math/big"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"loombloom/pkg/store"
	"loombloom/pkg/views"
)

type contextKey string

const orgContextKey contextKey = "organization"

// SessionCookieName is the name of the session cookie
const SessionCookieName = "session_token"

// GetOrg extracts the organization from the context.
func GetOrg(ctx context.Context) (store.Organization, bool) {
	org, ok := ctx.Value(orgContextKey).(store.Organization)
	return org, ok
}

// GenerateSessionToken creates a secure random token
func GenerateSessionToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// GenerateOTP produces a 6-digit random code
func GenerateOTP() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(900000))
	return n.Add(n, big.NewInt(100000)).String()
}

// OnboardingMiddleware checks the user session and handles redirects based on the onboarding state
func (api API) OnboardingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// Bypasses for static, health, and OAuth endpoints
		if path == "/healthz" || path == "/readyz" || path == "/setup" || path == "/login" || path == "/auth/google/login" || path == "/auth/google/callback" {
			next.ServeHTTP(w, r)
			return
		}

		// Read session token
		cookie, err := r.Cookie(SessionCookieName)
		if err != nil {
			// No session. If trying to access onboarding pages, let through
			if path == "/plans" || path == "/checkout" || path == "/payment/checkout" || path == "/payment/callback" {
				next.ServeHTTP(w, r)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Fetch session from database
		sess, err := api.store.GetSession(r.Context(), cookie.Value)
		if err != nil {
			// Invalid or expired session
			api.clearSessionCookie(w, r)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Fetch organization
		org, err := api.store.GetOrganization(r.Context(), sess.OrganizationID)
		if err != nil {
			api.clearSessionCookie(w, r)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Check onboarding state
		if org.SubscriptionPlan == "" || org.SubscriptionPlan == "inactive" {
			if path != "/plans" && path != "/checkout" && path != "/payment/checkout" && path != "/payment/callback" {
				http.Redirect(w, r, "/plans", http.StatusSeeOther)
				return
			}
		} else {
			// Fully onboarded. If trying to go back to onboarding/auth pages, redirect to dashboard
			if path == "/setup" || path == "/login" || path == "/plans" {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}

		// Inject organization into request context
		ctx := context.WithValue(r.Context(), orgContextKey, org)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (api API) createSessionCookie(w http.ResponseWriter, r *http.Request, orgID string) {
	token := GenerateSessionToken()
	expiresAt := time.Now().Add(24 * time.Hour)
	if _, err := api.store.CreateSession(r.Context(), orgID, token, expiresAt); err != nil {
		api.logger.Error("create session error", "error", err)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (api API) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// normalizePhone removes spaces/dashes and prepends +91 to 10-digit numbers
func normalizePhone(phone string) string {
	phone = strings.ReplaceAll(phone, " ", "")
	phone = strings.ReplaceAll(phone, "-", "")
	if len(phone) == 10 && !strings.HasPrefix(phone, "+") {
		return "+91" + phone
	}
	return phone
}

// --- Handlers ---

// setupPageHandler handles GET and POST for organization registration
func (api API) setupPageHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if r.URL.Query().Get("clear_google") == "1" {
			api.clearPendingGoogleCookie(w, r)
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		var pendingPtr *googleUserInfo
		if pending, ok := api.readPendingGoogleCookie(r); ok {
			pendingPtr = &pending
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.SetupPage(api.setupViewData("", pendingPtr)).Render(r.Context(), w)
		return
	}

	if r.Method == http.MethodPost {
		var pendingPtr *googleUserInfo
		if pending, ok := api.readPendingGoogleCookie(r); ok {
			pendingPtr = &pending
		}

		if err := r.ParseForm(); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = views.SetupPage(api.setupViewData("Failed to parse form: "+err.Error(), pendingPtr)).Render(r.Context(), w)
			return
		}

		name := strings.TrimSpace(r.FormValue("name"))
		gstNumber := strings.TrimSpace(r.FormValue("gst_number"))
		ownerName := strings.TrimSpace(r.FormValue("owner_name"))
		email := strings.TrimSpace(r.FormValue("owner_email"))
		phone := normalizePhone(strings.TrimSpace(r.FormValue("phone")))
		password := r.FormValue("password")

		var googleID string
		var passwordHash string
		if pendingPtr != nil {
			googleID = pendingPtr.ID
			email = pendingPtr.Email
			if ownerName == "" {
				ownerName = pendingPtr.Name
			}
			if name == "" || gstNumber == "" || ownerName == "" || phone == "" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_ = views.SetupPage(api.setupViewData("All fields are required.", pendingPtr)).Render(r.Context(), w)
				return
			}
		} else {
			if name == "" || gstNumber == "" || ownerName == "" || email == "" || phone == "" || password == "" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_ = views.SetupPage(api.setupViewData("All fields are required.", nil)).Render(r.Context(), w)
				return
			}

			hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil {
				api.logger.Error("failed to hash password", "error", err)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_ = views.SetupPage(api.setupViewData("Failed to process registration.", nil)).Render(r.Context(), w)
				return
			}
			passwordHash = string(hashedPassword)
		}

		api.logger.Info("New registration attempt", "enterprise", name, "email", email, "phone", phone, "google", googleID != "")

		// Create organization
		org, err := api.store.CreateOrganization(r.Context(), store.Organization{
			GoogleID:         googleID,
			Name:             name,
			GSTNumber:        gstNumber,
			OwnerName:        ownerName,
			OwnerEmail:       email,
			Phone:            phone,
			PhoneVerified:    true,
			SubscriptionPlan: "inactive",
			PasswordHash:     passwordHash,
		})
		if err != nil {
			api.logger.Error("failed to create organization", "error", err)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = views.SetupPage(api.setupViewData("Failed to create enterprise: "+err.Error(), pendingPtr)).Render(r.Context(), w)
			return
		}

		api.logger.Info("Organization registered successfully", "org_id", org.ID, "enterprise", name)
		if pendingPtr != nil {
			api.clearPendingGoogleCookie(w, r)
		}

		api.createSessionCookie(w, r, org.ID)
		http.Redirect(w, r, "/plans", http.StatusSeeOther)
	}
}

// loginPageHandler handles GET and POST for email/phone password login
func (api API) loginPageHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.LoginPage(r.URL.Query().Get("error"), api.googleOAuthEnabled()).Render(r.Context(), w)
		return
	}

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = views.LoginPage("Failed to parse form: "+err.Error(), api.googleOAuthEnabled()).Render(r.Context(), w)
			return
		}

		email := strings.TrimSpace(r.FormValue("email"))
		phone := normalizePhone(strings.TrimSpace(r.FormValue("phone")))
		password := r.FormValue("password")

		if (email == "" && phone == "") || password == "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = views.LoginPage("Please enter your email/phone and password.", api.googleOAuthEnabled()).Render(r.Context(), w)
			return
		}

		api.logger.Info("Login attempt", "email", email, "phone", phone)

		var org store.Organization
		var err error
		if email != "" {
			org, err = api.store.GetOrganizationByEmail(r.Context(), email)
		} else {
			org, err = api.store.GetOrganizationByPhone(r.Context(), phone)
		}

		if err != nil {
			api.logger.Warn("Login failed: no account found", "email", email, "phone", phone)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = views.LoginPage("Invalid credentials.", api.googleOAuthEnabled()).Render(r.Context(), w)
			return
		}

		if org.PasswordHash == "" && org.GoogleID != "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = views.LoginPage("This account uses Google Sign-In. Please continue with Google.", api.googleOAuthEnabled()).Render(r.Context(), w)
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(org.PasswordHash), []byte(password)); err != nil {
			api.logger.Warn("Login failed: invalid password", "email", email, "phone", phone)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = views.LoginPage("Invalid credentials.", api.googleOAuthEnabled()).Render(r.Context(), w)
			return
		}

		api.logger.Info("Login: account found and verified", "org_id", org.ID, "enterprise", org.Name)

		api.createSessionCookie(w, r, org.ID)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

// plansPageHandler renders the pricing grid
func (api API) plansPageHandler(w http.ResponseWriter, r *http.Request) {
	org, ok := GetOrg(r.Context())
	if !ok {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = views.PlansPage(org, "").Render(r.Context(), w)
}

// checkoutHandler initiates checkout by redirecting to payment screen
func (api API) checkoutHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/plans", http.StatusSeeOther)
		return
	}

	_ = r.ParseForm()
	plan := r.FormValue("plan")
	if plan == "" {
		plan = "starter"
	}

	// Redirect to mock payment gateway screen
	http.Redirect(w, r, "/payment/checkout?plan="+plan, http.StatusSeeOther)
}

// mockCheckoutPageHandler renders the mock Stripe/Razorpay payment interface
func (api API) mockCheckoutPageHandler(w http.ResponseWriter, r *http.Request) {
	plan := r.URL.Query().Get("plan")
	org, ok := GetOrg(r.Context())
	if !ok {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = views.MockCheckoutPage(org, plan).Render(r.Context(), w)
}

// mockPaymentCallbackHandler processes successful payment response
func (api API) mockPaymentCallbackHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/plans", http.StatusSeeOther)
		return
	}

	_ = r.ParseForm()
	plan := r.FormValue("plan")
	orgID := r.FormValue("org_id")

	if plan == "" || orgID == "" {
		http.Redirect(w, r, "/plans", http.StatusSeeOther)
		return
	}

	// Update organization plan status in DB
	err := api.store.UpdateSubscriptionPlan(r.Context(), orgID, plan)
	if err != nil {
		api.logger.Error("failed to activate subscription plan", "error", err)
		http.Redirect(w, r, "/plans", http.StatusSeeOther)
		return
	}

	api.logger.Info("Payment successful. Subscription activated.", "org_id", orgID, "plan", plan)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// logoutHandler clears session cookies
func (api API) logoutHandler(w http.ResponseWriter, r *http.Request) {
	org, _ := GetOrg(r.Context())
	cookie, err := r.Cookie(SessionCookieName)
	if err == nil {
		_ = api.store.DeleteSession(r.Context(), cookie.Value)
	}
	api.logger.Info("User logged out", "org_id", org.ID, "enterprise", org.Name)
	api.clearSessionCookie(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
