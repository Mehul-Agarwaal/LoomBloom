package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"loombloom/pkg/views"
)

const (
	oauthStateCookieName    = "oauth_state"
	googlePendingCookieName = "google_pending"
	googleUserInfoEndpoint  = "https://www.googleapis.com/oauth2/v2/userinfo"
)

// Option configures optional API behavior.
type Option func(*API)

// WithGoogleOAuth enables Google OAuth 2.0 login when clientID and clientSecret are provided.
func WithGoogleOAuth(clientID, clientSecret, redirectURL string) Option {
	return func(api *API) {
		clientID = strings.TrimSpace(clientID)
		clientSecret = strings.TrimSpace(clientSecret)
		redirectURL = strings.TrimSpace(redirectURL)
		if clientID == "" || clientSecret == "" {
			return
		}
		if redirectURL == "" {
			redirectURL = "http://localhost:8080/auth/google/callback"
		}
		api.googleOAuth = &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes: []string{
				"openid",
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/userinfo.profile",
			},
			Endpoint: google.Endpoint,
		}
		api.oauthSecret = clientSecret
	}
}

func (api API) googleOAuthEnabled() bool {
	return api.googleOAuth != nil
}

type googleUserInfo struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func redirectLoginError(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/login?error="+url.QueryEscape(msg), http.StatusSeeOther)
}

func (api API) setOAuthStateCookie(w http.ResponseWriter, r *http.Request, state string) {
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    state,
		Path:     "/",
		Expires:  time.Now().Add(10 * time.Minute),
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (api API) clearOAuthStateCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (api API) signPendingGoogleUser(user googleUserInfo) (string, error) {
	if api.oauthSecret == "" {
		return "", errors.New("oauth secret not configured")
	}
	payload, err := json.Marshal(user)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(api.oauthSecret))
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (api API) setPendingGoogleCookie(w http.ResponseWriter, r *http.Request, user googleUserInfo) error {
	val, err := api.signPendingGoogleUser(user)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     googlePendingCookieName,
		Value:    val,
		Path:     "/",
		Expires:  time.Now().Add(15 * time.Minute),
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (api API) readPendingGoogleCookie(r *http.Request) (googleUserInfo, bool) {
	if api.oauthSecret == "" {
		return googleUserInfo{}, false
	}
	cookie, err := r.Cookie(googlePendingCookieName)
	if err != nil || cookie.Value == "" {
		return googleUserInfo{}, false
	}
	encoded, sigEncoded, ok := strings.Cut(cookie.Value, ".")
	if !ok {
		return googleUserInfo{}, false
	}
	mac := hmac.New(sha256.New, []byte(api.oauthSecret))
	mac.Write([]byte(encoded))
	expectedSig := mac.Sum(nil)

	gotSig, err := base64.RawURLEncoding.DecodeString(sigEncoded)
	if err != nil || !hmac.Equal(gotSig, expectedSig) {
		return googleUserInfo{}, false
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return googleUserInfo{}, false
	}
	var user googleUserInfo
	if err := json.Unmarshal(raw, &user); err != nil {
		return googleUserInfo{}, false
	}
	if user.ID == "" || user.Email == "" {
		return googleUserInfo{}, false
	}
	return user, true
}

func (api API) clearPendingGoogleCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     googlePendingCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (api API) googleLoginHandler(w http.ResponseWriter, r *http.Request) {
	if !api.googleOAuthEnabled() {
		redirectLoginError(w, r, "Google Sign-In is not configured yet.")
		return
	}

	state := GenerateSessionToken()
	api.setOAuthStateCookie(w, r, state)

	authURL := api.googleOAuth.AuthCodeURL(state, oauth2.SetAuthURLParam("prompt", "select_account"))
	http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
}

func (api API) googleCallbackHandler(w http.ResponseWriter, r *http.Request) {
	if !api.googleOAuthEnabled() {
		redirectLoginError(w, r, "Google Sign-In is not configured yet.")
		return
	}

	if errParam := r.URL.Query().Get("error"); errParam != "" {
		api.clearOAuthStateCookie(w, r)
		api.logger.Warn("google oauth returned error", "error", errParam)
		redirectLoginError(w, r, "Google Sign-In was cancelled.")
		return
	}

	stateCookie, err := r.Cookie(oauthStateCookieName)
	api.clearOAuthStateCookie(w, r)
	queryState := r.URL.Query().Get("state")
	if err != nil || stateCookie.Value == "" || subtle.ConstantTimeCompare([]byte(stateCookie.Value), []byte(queryState)) != 1 {
		api.logger.Warn("google oauth state mismatch")
		redirectLoginError(w, r, "Invalid Google Sign-In session. Please try again.")
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		redirectLoginError(w, r, "Missing authorization code from Google.")
		return
	}

	tok, err := api.googleOAuth.Exchange(r.Context(), code)
	if err != nil {
		api.logger.Error("google oauth exchange failed", "error", err)
		redirectLoginError(w, r, "Failed to verify Google account. Please try again.")
		return
	}

	client := api.googleOAuth.Client(r.Context(), tok)
	resp, err := client.Get(googleUserInfoEndpoint)
	if err != nil {
		api.logger.Error("google userinfo request failed", "error", err)
		redirectLoginError(w, r, "Could not fetch Google profile. Please try again.")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		api.logger.Error("google userinfo returned non-200", "status", resp.StatusCode)
		redirectLoginError(w, r, "Could not fetch Google profile. Please try again.")
		return
	}

	var user googleUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		api.logger.Error("google userinfo decode failed", "error", err)
		redirectLoginError(w, r, "Failed to read Google profile.")
		return
	}
	if user.ID == "" || user.Email == "" {
		redirectLoginError(w, r, "Google account did not return an email address.")
		return
	}

	// 1. Existing account already linked to this Google ID.
	org, err := api.store.GetOrganizationByGoogleID(r.Context(), user.ID)
	if err == nil {
		api.logger.Info("Google login: matched google_id", "org_id", org.ID)
		api.createSessionCookie(w, r, org.ID)
		if org.SubscriptionPlan == "" || org.SubscriptionPlan == "inactive" {
			http.Redirect(w, r, "/plans", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	// 2. Existing account matching verified email — link Google ID and sign in.
	if user.VerifiedEmail {
		org, err = api.store.GetOrganizationByEmail(r.Context(), user.Email)
		if err == nil {
			if linkErr := api.store.LinkGoogleID(r.Context(), org.ID, user.ID); linkErr != nil {
				api.logger.Error("failed to link google_id", "org_id", org.ID, "error", linkErr)
				redirectLoginError(w, r, "Failed to link Google account.")
				return
			}
			api.logger.Info("Google login: linked existing account by email", "org_id", org.ID)
			api.createSessionCookie(w, r, org.ID)
			if org.SubscriptionPlan == "" || org.SubscriptionPlan == "inactive" {
				http.Redirect(w, r, "/plans", http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}

	// 3. New user — save verified Google profile in signed cookie and send to /setup.
	if err := api.setPendingGoogleCookie(w, r, user); err != nil {
		api.logger.Error("failed to set pending google cookie", "error", err)
		redirectLoginError(w, r, "Failed to start Google registration.")
		return
	}
	http.Redirect(w, r, "/setup", http.StatusSeeOther)
}

func (api API) setupViewData(errStr string, pending *googleUserInfo) views.SetupPageData {
	data := views.SetupPageData{
		Error:         errStr,
		GoogleEnabled: api.googleOAuthEnabled(),
	}
	if pending != nil {
		data.GooglePending = true
		data.OwnerName = pending.Name
		data.OwnerEmail = pending.Email
	}
	return data
}
