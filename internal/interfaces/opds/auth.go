package opds

import "encoding/json"

// MimeTypeOPDSAuthenticationJSON is the OPDS 2 authentication document media type.
const MimeTypeOPDSAuthenticationJSON = "application/opds-authentication+json"

// AuthenticationDocument describes how an OPDS 2 client can authenticate.
type AuthenticationDocument struct {
	Authentication []AuthenticationFlow `json:"authentication"`
	Title          string               `json:"title"`
	ID             string               `json:"id"`
	Description    string               `json:"description,omitempty"`
	Links          []AuthLink           `json:"links,omitempty"`
}

// AuthenticationFlow is one supported OPDS authentication flow.
type AuthenticationFlow struct {
	Type   string                `json:"type"`
	Labels *AuthenticationLabels `json:"labels,omitempty"`
}

// AuthenticationLabels customizes login form field labels for OPDS clients.
type AuthenticationLabels struct {
	Login    string `json:"login,omitempty"`
	Password string `json:"password,omitempty"`
}

// AuthLink is a minimal OPDS/WebPub link used in authentication documents.
type AuthLink struct {
	Rel  string `json:"rel,omitempty"`
	Href string `json:"href"`
	Type string `json:"type,omitempty"`
}

// NewAuthenticationDocument returns a Komga-compatible OPDS 2 auth document.
func NewAuthenticationDocument(baseURL string) *AuthenticationDocument {
	return &AuthenticationDocument{
		Authentication: []AuthenticationFlow{
			{
				Type: "http://opds-spec.org/auth/basic",
				Labels: &AuthenticationLabels{
					Login:    "Email",
					Password: "Password",
				},
			},
		},
		Title:       "Komga",
		ID:          baseURL + "/opds/v2/auth",
		Description: "Enter your email and password to authenticate.",
		Links: []AuthLink{
			{Rel: "help", Href: "https://komga.org"},
			{Rel: "logo", Href: baseURL + "/android-chrome-512x512.png"},
		},
	}
}

// ToJSON serializes the authentication document.
func (d *AuthenticationDocument) ToJSON() ([]byte, error) {
	return json.Marshal(d)
}
