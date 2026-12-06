package domain

// Branding is the public, per-installation application branding configuration.
type Branding struct {
	ID         int64
	Name       string
	AppName    string
	ThemeColor string
	LogoURL    string
	Active     bool
}
