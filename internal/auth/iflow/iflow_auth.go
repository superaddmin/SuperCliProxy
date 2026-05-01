package iflow

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/superaddmin/SuperCliProxy/v6/internal/config"
	"github.com/superaddmin/SuperCliProxy/v6/internal/util"
	log "github.com/sirupsen/logrus"
)

const (
	iFlowOAuthTokenEndpoint     = "https://iflow.cn/oauth/token"
	iFlowOAuthAuthorizeEndpoint = "https://iflow.cn/oauth"
	iFlowUserInfoEndpoint       = "https://iflow.cn/api/oauth/getUserInfo"
	iFlowSuccessRedirectURL     = "https://iflow.cn/oauth/success"
	iFlowRedirectHost           = "127.0.0.1"

	iFlowAPIKeyEndpoint = "https://platform.iflow.cn/api/openapi/apikey"
	iflowOAuthBodyLabel = "iflow-oauth"

	iFlowOAuthClientID     = "10009311001"
	iFlowOAuthClientSecret = "4Z3YjXycVsQvyGF1etiNlIBB4RsqSDtW"
)

const DefaultAPIBaseURL = "https://apis.iflow.cn/v1"
const SuccessRedirectURL = iFlowSuccessRedirectURL
const CallbackPort = 11451

type IFlowTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int    `json:"expires_in"`
}

type IFlowTokenData struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	Scope        string
	Expire       string
	APIKey       string
	Email        string
	Phone        string
}

type IFlowUserInfo struct {
	Email  string `json:"email"`
	Phone  string `json:"phone"`
	APIKey string `json:"apiKey"`
}

type IFlowCookieTokenData struct {
	APIKey     string
	Expire     string
	ExpireTime string
	Email      string
	Cookie     string
	Type       string
}

type IFlowAuth struct {
	httpClient *http.Client
}

func NewIFlowAuth(cfg *config.Config) *IFlowAuth {
	client := &http.Client{Timeout: 30 * time.Second}
	return &IFlowAuth{httpClient: util.SetProxy(&cfg.SDKConfig, client)}
}

func (ia *IFlowAuth) AuthorizationURL(state string, port int) (authURL, redirectURI string) {
	redirectURI = fmt.Sprintf("http://%s:%d/oauth2callback", iFlowRedirectHost, port)
	values := url.Values{}
	values.Set("loginMethod", "phone")
	values.Set("type", "phone")
	values.Set("redirect", redirectURI)
	values.Set("state", state)
	values.Set("client_id", iFlowOAuthClientID)
	authURL = fmt.Sprintf("%s?%s", iFlowOAuthAuthorizeEndpoint, values.Encode())
	return authURL, redirectURI
}

func (ia *IFlowAuth) ExchangeCodeForTokens(ctx context.Context, code, redirectURI string) (*IFlowTokenData, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", iFlowOAuthClientID)
	form.Set("client_secret", iFlowOAuthClientSecret)

	req, err := ia.newTokenRequest(ctx, form)
	if err != nil {
		return nil, err
	}

	return ia.doTokenRequest(ctx, req)
}

func (ia *IFlowAuth) RefreshTokens(ctx context.Context, refreshToken string) (*IFlowTokenData, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", iFlowOAuthClientID)
	form.Set("client_secret", iFlowOAuthClientSecret)

	req, err := ia.newTokenRequest(ctx, form)
	if err != nil {
		return nil, err
	}

	return ia.doTokenRequest(ctx, req)
}

func (ia *IFlowAuth) newTokenRequest(ctx context.Context, form url.Values) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, iFlowOAuthTokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("iflow token: create request failed: %w", err)
	}

	basic := base64.StdEncoding.EncodeToString([]byte(iFlowOAuthClientID + ":" + iFlowOAuthClientSecret))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Basic "+basic)
	return req, nil
}

func (ia *IFlowAuth) doTokenRequest(ctx context.Context, req *http.Request) (*IFlowTokenData, error) {
	resp, err := ia.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("iflow token: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := util.ReadHTTPResponseBody("iflow-oauth", resp.Body)
	if err != nil {
		return nil, fmt.Errorf("iflow token: read response failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		log.Debugf("iflow token request failed: status=%d body=%s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("iflow token: %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tokenResp IFlowTokenResponse
	if err = json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("iflow token: decode response failed: %w", err)
	}

	data := &IFlowTokenData{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		TokenType:    tokenResp.TokenType,
		Scope:        tokenResp.Scope,
		Expire:       time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second).Format(time.RFC3339),
	}

	if tokenResp.AccessToken == "" {
		log.Debug(string(body))
		return nil, fmt.Errorf("iflow token: missing access token in response")
	}

	info, errAPI := ia.FetchUserInfo(ctx, tokenResp.AccessToken)
	if errAPI != nil {
		return nil, fmt.Errorf("iflow token: fetch user info failed: %w", errAPI)
	}
	if strings.TrimSpace(info.APIKey) == "" {
		return nil, fmt.Errorf("iflow token: empty api key returned")
	}
	email := strings.TrimSpace(info.Email)
	if email == "" {
		email = strings.TrimSpace(info.Phone)
	}
	if email == "" {
		return nil, fmt.Errorf("iflow token: missing account email/phone in user info")
	}
	data.APIKey = info.APIKey
	data.Email = email
	data.Phone = strings.TrimSpace(info.Phone)

	return data, nil
}

func (ia *IFlowAuth) FetchUserInfo(ctx context.Context, accessToken string) (*IFlowUserInfo, error) {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil, fmt.Errorf("iflow userinfo: missing access token")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, iFlowUserInfoEndpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("iflow userinfo: create request failed: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := ia.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("iflow userinfo: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := util.ReadHTTPResponseBody(iflowOAuthBodyLabel, resp.Body)
	if err != nil {
		return nil, fmt.Errorf("iflow userinfo: read response failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("iflow userinfo: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var wrapper struct {
		Data IFlowUserInfo `json:"data"`
	}
	if err = json.Unmarshal(body, &wrapper); err == nil {
		wrapper.Data.Email = strings.TrimSpace(wrapper.Data.Email)
		wrapper.Data.Phone = strings.TrimSpace(wrapper.Data.Phone)
		wrapper.Data.APIKey = strings.TrimSpace(wrapper.Data.APIKey)
		if wrapper.Data.Email != "" || wrapper.Data.Phone != "" || wrapper.Data.APIKey != "" {
			return &wrapper.Data, nil
		}
	}

	var info IFlowUserInfo
	if err = json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("iflow userinfo: decode response failed: %w", err)
	}
	info.Email = strings.TrimSpace(info.Email)
	info.Phone = strings.TrimSpace(info.Phone)
	info.APIKey = strings.TrimSpace(info.APIKey)
	return &info, nil
}

func (ia *IFlowAuth) CreateTokenStorage(tokenData *IFlowTokenData) *IFlowTokenStorage {
	if tokenData == nil {
		return &IFlowTokenStorage{Type: "iflow"}
	}
	return &IFlowTokenStorage{
		AccessToken:  tokenData.AccessToken,
		RefreshToken: tokenData.RefreshToken,
		LastRefresh:  time.Now().Format(time.RFC3339),
		Expire:       tokenData.Expire,
		APIKey:       tokenData.APIKey,
		Email:        tokenData.Email,
		TokenType:    tokenData.TokenType,
		Scope:        tokenData.Scope,
		Type:         "iflow",
	}
}

func (ia *IFlowAuth) AuthenticateWithCookie(ctx context.Context, cookie string) (*IFlowCookieTokenData, error) {
	_ = ctx
	normalized, err := NormalizeCookie(cookie)
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("iflow cookie authentication is temporarily unavailable for cookie %q", ExtractBXAuth(normalized))
}

func (ia *IFlowAuth) CreateCookieTokenStorage(tokenData *IFlowCookieTokenData) *IFlowTokenStorage {
	if tokenData == nil {
		return &IFlowTokenStorage{Type: "iflow"}
	}
	expire := tokenData.ExpireTime
	if strings.TrimSpace(expire) == "" {
		expire = tokenData.Expire
	}
	return &IFlowTokenStorage{
		LastRefresh: time.Now().Format(time.RFC3339),
		Expire:      expire,
		APIKey:      tokenData.APIKey,
		Email:       tokenData.Email,
		Cookie:      tokenData.Cookie,
		Type:        "iflow",
	}
}

func ShouldRefreshAPIKey(expire string) (bool, time.Time, error) {
	trimmed := strings.TrimSpace(expire)
	if trimmed == "" {
		return true, time.Time{}, nil
	}
	expireTime, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return true, time.Time{}, err
	}
	return time.Until(expireTime) <= 24*time.Hour, expireTime, nil
}

func (ia *IFlowAuth) RefreshAPIKey(ctx context.Context, cookie, email string) (*IFlowCookieTokenData, error) {
	_ = email
	return ia.AuthenticateWithCookie(ctx, cookie)
}
