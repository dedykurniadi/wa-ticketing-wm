package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"wa-ticketing/internal/ai"
	"wa-ticketing/internal/api"
	"wa-ticketing/internal/auth"
	"wa-ticketing/internal/config"
	"wa-ticketing/internal/fetch"
	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/logbuf"
	"wa-ticketing/internal/media"
	"wa-ticketing/internal/model"
	"wa-ticketing/internal/realtime"
	"wa-ticketing/internal/store"
	"wa-ticketing/web"
)

const usage = `Perintah:
  server                                  jalankan aplikasi
  server migrate                          jalankan migration lalu keluar
  server agent-add <username> <cs|noc|admin> <nama...>
                                          buat agent, password acak dicetak sekali
  server agent-passwd <username>          reset password agent (semua sesi dikeluarkan)
  server import-wa --file msgstore.db.crypt15 ...   impor history dari backup WhatsApp (lihat --help)`

func main() {
	logBuf := logbuf.New(slog.NewJSONHandler(os.Stdout, nil), 300)
	log := slog.New(logBuf)
	slog.SetDefault(log)

	if err := run(log, logBuf); err != nil {
		log.Error("server berhenti dengan error", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, logBuf *logbuf.Buffer) error {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "", "migrate", "agent-add", "agent-passwd", "import-wa":
	default:
		fmt.Fprintln(os.Stderr, usage)
		return fmt.Errorf("perintah tidak dikenal: %q", cmd)
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if err := store.Migrate(cfg.DatabaseURL); err != nil {
		return err
	}
	log.Info("migration selesai")
	if cmd == "migrate" {
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	switch cmd {
	case "agent-add":
		return agentAdd(ctx, st, cfg.Mode, os.Args[2:])
	case "agent-passwd":
		return agentPasswd(ctx, st, os.Args[2:])
	case "import-wa":
		return importWA(ctx, st, cfg.Location, media.Disk{Dir: cfg.MediaDir}, os.Args[2:])
	}

	if err := st.PurgeSessions(ctx); err != nil {
		log.Warn("bersihkan sesi kedaluwarsa gagal", "err", err)
	}
	if appN, remN, err := st.ApplyPendingSecretEdits(ctx); err != nil {
		log.Warn("proses edit pesan tertunda gagal", "err", err)
	} else if appN > 0 || remN > 0 {
		log.Info("edit pesan lama diproses", "diperbarui", appN, "dibersihkan", remN)
	}

	var (
		gw    gateway.Gateway
		evo   *gateway.Evolution
		waMgr api.WhatsAppManager
		wm    *gateway.WhatsmeowGateway
	)
	if strings.TrimSpace(cfg.EvolutionBaseURL) != "" {
		evo = gateway.NewEvolution(cfg.EvolutionBaseURL, cfg.EvolutionAPIKey, cfg.EvolutionInstance)
		evo.SetSelfJIDs(cfg.SelfJIDs)
		gw = evo
		waMgr = evo
	} else {
		var err error
		wm, err = gateway.NewWhatsmeow(ctx, cfg.DatabaseURL, cfg.EvolutionInstance, log)
		if err != nil {
			return fmt.Errorf("inisialisasi whatsmeow: %w", err)
		}
		wm.SetSelfJIDs(cfg.SelfJIDs)
		wm.LookupRaw = st.GetMessageRaw
		gw = wm
		waMgr = wm
		defer wm.Close()
	}
	hub := realtime.NewHub()

	namer := &api.GroupNamer{
		Gateway: gw,
		Store:   st,
		Context: ctx,
		OnNamed: func() { hub.Publish(realtime.Event{Type: "chats"}) },
		Log:     log,
	}
	go namer.Backfill(ctx)

	disk := media.Disk{Dir: cfg.MediaDir}
	downloader := &media.Downloader{
		Gateway: gw,
		Store:   st,
		Disk:    disk,
		OnDone: func(chatID, messageID int64) {
			hub.Publish(realtime.Event{Type: "media", ChatID: chatID, MessageID: messageID})
		},
		Log: log,
	}
	go downloader.Run(ctx)
	downloader.Notify() // antrean lama (mis. hasil backfill migrasi)

	imgFetcher := &fetch.Fetcher{MaxBytes: 2 << 20}
	syncer := &api.Syncer{
		Gateway:    gw,
		Store:      st,
		Context:    ctx,
		FetchImage: imgFetcher.Image,
		OnDone:     func() { hub.Publish(realtime.Event{Type: "chats"}) },
		OnChatRead: func(chatID int64) { hub.Publish(realtime.Event{Type: "chats", ChatID: chatID}) },
		Active:     func() bool { return hub.Subscribers() > 0 },
		// Jangan membebani server WA: sinkron penuh dari webhook maksimal tiap 30 menit,
		// sinkron pertama setelah start ditunda, panggilan per-grup diberi jeda.
		MinInterval: 30 * time.Minute,
		StartDelay:  2 * time.Minute,
		GroupPause:  500 * time.Millisecond,
		Log:         log,
	}
	go syncer.Loop(ctx, 6*time.Hour)
	// HP WA = sumber kebenaran status baca. Evolution tidak mengirim webhook saat grup dibaca di HP,
	// jadi status baca ditanyakan berkala: 10 dtk saat ada agen online, 60 dtk saat tidak ada.
	go syncer.ReadStatusLoop(ctx, 10*time.Second, 60*time.Second)

	onSaved := func(sv model.SavedMessage) {
		if sv.Edited || sv.Deleted || sv.Reaction {
			hub.Publish(realtime.Event{Type: "updated", ChatID: sv.ChatID, MessageID: sv.ID})
			return
		}
		hub.Publish(realtime.Event{Type: "message", ChatID: sv.ChatID, MessageID: sv.ID})
		if sv.MediaPending {
			downloader.Notify()
		}
		if sv.ChatType == string(gateway.ChatGroup) && sv.ChatName == "" {
			namer.Request(sv.ChatID, sv.ChatJID)
		}
	}
	syncer.OnMessage = onSaved

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := st.Ping(pctx); err != nil {
			log.Error("healthz: db tidak sehat", "err", err)
			http.Error(w, "db error", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	webhookHandler := &api.WebhookHandler{
		Secret:   cfg.WebhookSecret,
		Instance: cfg.EvolutionInstance,
		Gateway:  gw,
		Saver:    st,
		OnSaved:  onSaved,
		OnUpdated: func(chatID, messageID int64) {
			if downloader != nil {
				downloader.Notify()
			}
			hub.Publish(realtime.Event{Type: "updated", ChatID: chatID, MessageID: messageID})
		},
		OnChatRead: func(chatID int64) {
			hub.Publish(realtime.Event{Type: "chats", ChatID: chatID})
		},
		OnSync: func(event string) {
			// contacts.* muncul hampir tiap pesan (update foto profil); tidak perlu sinkron penuh.
			// Kontak/foto tetap diperbarui oleh sinkron berkala.
			if strings.HasPrefix(event, "contacts.") {
				return
			}
			syncer.Trigger()
		},
		Log: log,
	}
	mux.Handle("POST /webhook/evolution", webhookHandler)
	mux.Handle("POST /webhook/evolution/", webhookHandler)

	var (
		wmEventMu   sync.Mutex
		wmLastAt    time.Time
		wmLastEvent string
	)
	webhookStats := webhookHandler.LastEvent
	if wm != nil {
		webhookStats = func() (time.Time, string) {
			wmEventMu.Lock()
			defer wmEventMu.Unlock()
			return wmLastAt, wmLastEvent
		}
		wm.OnSync = func(string) { syncer.Trigger() }
		wm.OnEvent = func(ev *gateway.Event) {
			if ev == nil {
				return
			}
			wmEventMu.Lock()
			wmLastAt = time.Now()
			wmLastEvent = ev.Name
			wmEventMu.Unlock()
			for _, m := range ev.Messages {
				sv, serr := st.SaveMessage(ctx, m)
				if serr != nil {
					log.Error("whatsmeow: gagal simpan pesan", "id", m.WAMessageID, "err", serr)
					continue
				}
				if sv.Inserted || sv.Edited || sv.Deleted || sv.Reaction {
					onSaved(sv)
				}
			}
			for _, u := range ev.Updates {
				chatID, msgID, changed, uerr := st.UpdateMessageStatus(ctx, u.ChatJID, u.WAMessageID, u.Status)
				if uerr == nil && changed {
					hub.Publish(realtime.Event{Type: "updated", ChatID: chatID, MessageID: msgID})
				}
			}
			for _, del := range ev.Deletes {
				chatID, msgID, changed, derr := st.MarkMessageDeleted(ctx, del.ChatJID, del.TargetWAID, del.DeletedAt)
				if derr == nil && changed {
					hub.Publish(realtime.Event{Type: "updated", ChatID: chatID, MessageID: msgID})
				}
			}
			for _, rjid := range ev.ReadChats {
				chatID, changed, rerr := st.MarkChatReadByJID(ctx, rjid)
				if rerr == nil && changed {
					hub.Publish(realtime.Event{Type: "chats", ChatID: chatID})
				}
			}
		}
		if err := wm.Connect(ctx); err != nil {
			log.Warn("whatsmeow: gagal konek saat startup", "err", err)
		}
	}

	aiClient := &ai.Client{BaseURL: cfg.AIBaseURL, APIKey: cfg.AIAPIKey, Model: cfg.AIModel}
	(&api.Server{
		Store:         st,
		Gateway:       gw,
		Evolution:     evo,
		WA:            waMgr,
		WebhookURL:             cfg.WebhookURL,
		WebhookSecret:          cfg.WebhookSecret,
		MultiPingWebhookSecret: cfg.MultiPingWebhookSecret,
		Hub:           hub,
		Syncer:        syncer,
		Disk:          disk,
		Loc:           cfg.Location,
		Log:           log,
		AI:            aiClient,
		SendEnabled:   cfg.SendEnabled,
		Mode:          cfg.Mode,
		StartedAt:     time.Now(),
		WebhookStats:  webhookStats,
		LogRecent:     logBuf.Recent,
		FetchImage:    imgFetcher.Image,
	}).Routes(mux)

	static := http.FileServerFS(web.FS)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/favicon.svg", http.StatusMovedPermanently)
	})
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	}))

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:           api.SecurityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	// Konfigurasi webhook otomatis ke Evolution API di background saat startup
	if cfg.WebhookURL != "" && cfg.WebhookSecret != "" && evo != nil {
		go func() {
			select {
			case <-time.After(3 * time.Second):
			case <-ctx.Done():
				return
			}
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer bgCancel()

			active := evo.ActiveInstance()
			if active != "" {
				if err := evo.ConfigureWebhook(bgCtx, active, cfg.WebhookURL, cfg.WebhookSecret); err != nil {
					log.Warn("startup: auto-configure webhook gagal", "instance", active, "err", err)
				} else {
					log.Info("startup: webhook berhasil dikonfigurasi ke Evolution", "instance", active, "url", cfg.WebhookURL)
				}
			} else {
				instances, err := evo.FetchInstances(bgCtx)
				if err == nil && len(instances) == 1 {
					inst := instances[0].Name
					evo.SetActiveInstance(inst)
					if err := evo.ConfigureWebhook(bgCtx, inst, cfg.WebhookURL, cfg.WebhookSecret); err == nil {
						log.Info("startup: 1 instance terdeteksi & webhook berhasil dikonfigurasi", "instance", inst)
					}
				}
			}
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server berjalan", "port", cfg.Port, "env", cfg.Env, "tz", cfg.Location.String(), "send_enabled", cfg.SendEnabled, "mode", cfg.Mode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		stop() // pulihkan handler sinyal default agar Ctrl+C kedua langsung mematikan proses jika masih menunggu
		log.Info("shutdown diminta")
	case err := <-errCh:
		return err
	}

	hub.Close()
	shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		_ = srv.Close()
		return err
	}
	return nil
}

func agentAdd(ctx context.Context, st *store.Store, mode string, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("pemakaian: server agent-add <username> <cs|noc|admin> <nama...>")
	}
	username := strings.ToLower(strings.TrimSpace(args[0]))
	role := args[1]
	name := strings.TrimSpace(strings.Join(args[2:], " "))
	if username == "" || name == "" {
		return errors.New("username dan nama tidak boleh kosong")
	}
	if mode == "personal" && role != "admin" {
		return fmt.Errorf("mode personal hanya mendukung role admin (bukan %q)", role)
	}
	if role != "cs" && role != "noc" && role != "admin" {
		return fmt.Errorf("role harus cs, noc, atau admin (bukan %q)", role)
	}
	pw, err := auth.GeneratePassword(14)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if _, err := st.CreateAgent(ctx, username, name, role, hash); err != nil {
		return err
	}
	fmt.Printf("Agent dibuat\n  username: %s\n  nama:     %s\n  role:     %s\n  password: %s\n(password hanya ditampilkan sekali)\n", username, name, role, pw)
	return nil
}

func agentPasswd(ctx context.Context, st *store.Store, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("pemakaian: server agent-passwd <username>")
	}
	pw, err := auth.GeneratePassword(14)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := st.SetAgentPassword(ctx, args[0], hash); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return fmt.Errorf("agent %q tidak ditemukan", args[0])
		}
		return err
	}
	fmt.Printf("Password baru untuk %s: %s\n(semua sesi lama dikeluarkan; ditampilkan sekali)\n", strings.ToLower(args[0]), pw)
	return nil
}
