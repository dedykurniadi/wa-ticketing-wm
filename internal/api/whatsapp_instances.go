package api

import (
	"context"
	"net/http"
	"strings"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/model"
)

// WhatsAppManager mengabstraksi manajemen sesi WhatsApp (Evolution API maupun whatsmeow).
type WhatsAppManager interface {
	ActiveInstance() string
	SetActiveInstance(name string)
	FetchInstances(ctx context.Context) ([]gateway.InstanceInfo, error)
	CreateInstance(ctx context.Context, name string) (*gateway.QRCodeResult, error)
	ConnectInstance(ctx context.Context, name string) (*gateway.QRCodeResult, error)
	ConnectionState(ctx context.Context, name string) (string, error)
	LogoutInstance(ctx context.Context, name string) error
	DeleteInstance(ctx context.Context, name string) error
}

func (s *Server) waManager() WhatsAppManager {
	if s.WA != nil {
		return s.WA
	}
	if s.Evolution != nil {
		return s.Evolution
	}
	return nil
}

func (s *Server) checkEvolution(w http.ResponseWriter) bool {
	if s.waManager() == nil {
		writeErr(w, http.StatusServiceUnavailable, "Gateway WhatsApp belum terhubung atau belum dikonfigurasi")
		return false
	}
	return true
}

func (s *Server) handleListWhatsAppInstances(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if !s.checkEvolution(w) {
		return
	}
	instances, err := s.waManager().FetchInstances(r.Context())
	if err != nil {
		s.log().Error("ambil daftar instance gagal", "err", err)
		writeErr(w, http.StatusBadGateway, "gagal menghubungi gateway WhatsApp: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instances":       instances,
		"active_instance": s.waManager().ActiveInstance(),
	})
}

func (s *Server) handleCreateWhatsAppInstance(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if !s.checkEvolution(w) {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "nama instance wajib diisi (contoh: wa-cs, wa-support)")
		return
	}

	wa := s.waManager()
	qr, err := wa.CreateInstance(r.Context(), name)
	if err != nil {
		s.log().Error("buat instance gagal", "name", name, "err", err)
		writeErr(w, http.StatusBadGateway, "gagal membuat instance: "+err.Error())
		return
	}

	// Otomatis pasang webhook WATI jika memakai Evolution
	if s.Evolution != nil && s.WebhookURL != "" {
		if werr := s.Evolution.ConfigureWebhook(r.Context(), name, s.WebhookURL, s.WebhookSecret); werr != nil {
			s.log().Warn("auto configure webhook gagal saat buat instance", "name", name, "err", werr)
		} else {
			s.log().Info("webhook terpasang otomatis ke instance baru", "name", name, "url", s.WebhookURL)
		}
	}

	// Jadikan instance baru ini sebagai instance aktif jika belum ada instance aktif
	if wa.ActiveInstance() == "" {
		wa.SetActiveInstance(name)
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"name":            name,
		"qr":              qr,
		"active_instance": wa.ActiveInstance(),
	})
}

func (s *Server) handleGetWhatsAppInstanceQR(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if !s.checkEvolution(w) {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "nama instance tidak valid")
		return
	}

	wa := s.waManager()
	state, err := wa.ConnectionState(r.Context(), name)
	if err != nil {
		s.log().Warn("cek status koneksi instance gagal", "name", name, "err", err)
	}
	if state == "open" {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "open",
			"name":   name,
		})
		return
	}

	qr, err := wa.ConnectInstance(r.Context(), name)
	if err != nil {
		s.log().Error("ambil qr connect instance gagal", "name", name, "err", err)
		writeErr(w, http.StatusBadGateway, "gagal mengambil QR code: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": state,
		"name":   name,
		"qr":     qr,
	})
}

func (s *Server) handleGetWhatsAppInstanceStatus(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if !s.checkEvolution(w) {
		return
	}
	wa := s.waManager()
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		name = wa.ActiveInstance()
	}
	state, err := wa.ConnectionState(r.Context(), name)
	if err != nil {
		s.log().Error("cek status koneksi instance gagal", "name", name, "err", err)
		writeErr(w, http.StatusBadGateway, "gagal mengecek status: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": state,
		"name":   name,
	})
}

func (s *Server) handleSetActiveWhatsAppInstance(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if !s.checkEvolution(w) {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "nama instance tidak valid")
		return
	}

	wa := s.waManager()
	wa.SetActiveInstance(name)

	// Pastikan webhook terkonfigurasi jika memakai Evolution
	var webhookErr string
	if s.Evolution != nil && s.WebhookURL != "" {
		if err := s.Evolution.ConfigureWebhook(r.Context(), name, s.WebhookURL, s.WebhookSecret); err != nil {
			s.log().Warn("gagal konfigurasi webhook", "name", name, "err", err)
			webhookErr = err.Error()
		} else {
			s.log().Info("webhook berhasil dikonfigurasi untuk instance", "name", name, "url", s.WebhookURL)
		}
	}

	// Trigger sinkronisasi jika syncer aktif
	if s.Syncer != nil {
		s.Syncer.Start()
	}

	res := map[string]any{
		"active_instance": name,
		"status":          "ok",
	}
	if webhookErr != "" {
		res["webhook_warning"] = webhookErr
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLogoutWhatsAppInstance(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if !s.checkEvolution(w) {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "nama instance tidak valid")
		return
	}

	if err := s.waManager().LogoutInstance(r.Context(), name); err != nil {
		s.log().Error("logout instance gagal", "name", name, "err", err)
		writeErr(w, http.StatusBadGateway, "gagal logout instance: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "logged_out",
		"message": "berhasil logout dari WhatsApp",
	})
}

func (s *Server) handleDeleteWhatsAppInstance(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if !s.checkEvolution(w) {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "nama instance tidak valid")
		return
	}

	wa := s.waManager()
	if err := wa.DeleteInstance(r.Context(), name); err != nil {
		s.log().Error("hapus instance gagal", "name", name, "err", err)
		writeErr(w, http.StatusBadGateway, "gagal menghapus instance: "+err.Error())
		return
	}

	if strings.EqualFold(wa.ActiveInstance(), name) {
		wa.SetActiveInstance("")
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "deleted",
		"message": "instance berhasil dihapus",
	})
}
