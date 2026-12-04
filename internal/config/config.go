// Package config memuat konfigurasi aplikasi dari environment variable.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Env         string
	Host        string
	Port        string
	DatabaseURL string
	Location    *time.Location

	EvolutionBaseURL  string
	EvolutionAPIKey   string
	EvolutionInstance string
	WebhookSecret          string
	WebhookURL             string
	MultiPingWebhookSecret string
	SelfJIDs               []string // SELF_JIDS: identitas akun sendiri (LID/nomor), dipisah koma

	MediaDir    string // lokasi berkas lampiran (metadata ada di DB)
	SendEnabled bool   // SEND_ENABLED=true untuk mengizinkan kirim pesan WA (default mati)
	Mode        string // APP_MODE: "business" (default; tiket, layanan, laporan, multi role) atau "personal" (hanya inbox, peran admin)

	// Gateway AI (kompatibel OpenAI). Ketiganya harus terisi agar tombol "Analisa AI" aktif.
	AIBaseURL string
	AIAPIKey  string
	AIModel   string
}

// Load membaca env. DATABASE_URL dan WEBHOOK_SECRET wajib. Variabel Evolution
// (BASE_URL, API_KEY, INSTANCE) hanya dibutuhkan untuk mengirim pesan dan
// memfilter instance; EVOLUTION_INSTANCE kosong berarti semua instance diterima.
func Load() (*Config, error) {
	c := &Config{
		Env:               getenv("APP_ENV", "dev"),
		Host:              strings.TrimSpace(os.Getenv("APP_HOST")),
		Port:              getenv("APP_PORT", "8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		EvolutionBaseURL:  os.Getenv("EVOLUTION_BASE_URL"),
		EvolutionAPIKey:   os.Getenv("EVOLUTION_API_KEY"),
		EvolutionInstance: getenv("WA_INSTANCE_NAME", os.Getenv("EVOLUTION_INSTANCE")),
		WebhookSecret:          os.Getenv("WEBHOOK_SECRET"),
		MultiPingWebhookSecret: os.Getenv("MULTIPING_WEBHOOK_SECRET"),
		SelfJIDs:               splitList(os.Getenv("SELF_JIDS")),
		WebhookURL:        getenv("WEBHOOK_URL", "http://wati:8080/webhook/evolution"),
		MediaDir:          getenv("MEDIA_DIR", "./data/media"),
		SendEnabled:       parseBool(os.Getenv("SEND_ENABLED")),
		AIBaseURL:         os.Getenv("AI_BASE_URL"),
		AIAPIKey:          os.Getenv("AI_API_KEY"),
		AIModel:           os.Getenv("AI_MODEL"),
	}

	c.Mode = strings.ToLower(strings.TrimSpace(os.Getenv("APP_MODE")))
	switch c.Mode {
	case "":
		c.Mode = "business"
	case "business", "personal":
	default:
		return nil, fmt.Errorf("APP_MODE %q tidak valid (pakai business atau personal)", c.Mode)
	}

	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL wajib diisi")
	}
	// WEBHOOK_SECRET hanya wajib jika memakai Evolution API (EVOLUTION_BASE_URL terisi).
	// Pada mode whatsmeow murni, event masuk langsung lewat koneksi socket tanpa webhook HTTP.
	if c.EvolutionBaseURL != "" {
		if c.WebhookSecret == "" {
			return nil, errors.New("WEBHOOK_SECRET wajib diisi (buat dengan: openssl rand -hex 32)")
		}
		if strings.EqualFold(c.Env, "prod") || strings.EqualFold(c.Env, "production") {
			if len(c.WebhookSecret) < 24 || strings.Contains(c.WebhookSecret, "ganti-dengan") {
				return nil, errors.New("WEBHOOK_SECRET minimal 24 karakter acak pada mode production")
			}
		}
	}

	tz := getenv("APP_TIMEZONE", "Asia/Jakarta")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("APP_TIMEZONE %q tidak valid: %w", tz, err)
	}
	c.Location = loc

	return c, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseBool(v string) bool {
	v = strings.TrimSpace(v)
	return strings.EqualFold(v, "true") || v == "1"
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
