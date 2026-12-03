package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/model"
)

const (
	maxPicturesPerRun    = 100
	defaultMessageWindow = 72 * time.Hour
	defaultMessagePages  = 20
	maxGroupInfoPerRun   = 10 // panggilan findGroupInfos (ke server WA) per putaran
)

// SyncStore adalah bagian store yang dipakai Syncer.
type SyncStore interface {
	SyncGroups(ctx context.Context, groups []gateway.Group) (groupsN, membersN int, err error)
	SyncGroup(ctx context.Context, g gateway.Group) (int, error)
	GroupJIDsNeedingSync(ctx context.Context, limit int) ([]string, error)
	UpsertContacts(ctx context.Context, cs []gateway.Contact) (int, error)
	PicturesToFetch(ctx context.Context, limit int) ([]model.PictureJob, error)
	SavePicture(ctx context.Context, jid, mime string, data []byte, sha, sourceURL string) error
	SaveMessage(ctx context.Context, m gateway.Message) (model.SavedMessage, error)
	MarkChatReadByJID(ctx context.Context, chatJID string) (chatID int64, changed bool, err error)
	SyncChatUnreadFromWA(ctx context.Context, chatJID string, unreadCount int) (chatID int64, changed bool, err error)
	UpdateMessageStatus(ctx context.Context, chatJID, waMessageID string, status int) (chatID, messageID int64, changed bool, err error)
}

type SyncStatus struct {
	Running   bool       `json:"running"`
	LastAt    *time.Time `json:"last_at"`
	LastError string     `json:"last_error"`
	Messages  int        `json:"messages"`
	Groups    int        `json:"groups"`
	Members   int        `json:"members"`
	Contacts  int        `json:"contacts"`
	Pictures  int        `json:"pictures"`
}

// Syncer menyinkronkan pesan terbaru (catch-up), grup (beserta anggota), kontak, dan foto dari gateway ke DB.
// Hanya satu sinkronisasi berjalan sekaligus; permintaan yang datang selagi
// berjalan digabung menjadi satu putaran ulang.
type Syncer struct {
	Gateway       gateway.Gateway
	Store         SyncStore
	Context       context.Context           // konteks siklus hidup server; opsional (default context.Background)
	OnDone        func()                    // dipanggil setelah selesai (mis. menyegarkan UI); boleh nil
	OnMessage     func(model.SavedMessage)  // dipanggil untuk setiap pesan baru yang tersimpan saat catch-up; boleh nil
	OnChatRead    func(chatID int64)        // dipanggil saat status baca chat terbarui; boleh nil
	Log           *slog.Logger
	Debounce      time.Duration // jeda untuk Trigger; default 8 detik
	MessageWindow time.Duration // mundur berapa lama untuk catch-up pesan; default 72 jam
	MessagePages  int           // maks halaman findMessages per putaran; default 20

	// MinInterval: jarak minimum antar sinkron penuh yang dipicu Trigger (webhook); 0 = tanpa batas.
	// Trigger yang datang lebih cepat ditunda, bukan dibuang. Start() (awal, berkala, manual) tidak dibatasi.
	MinInterval time.Duration
	// StartDelay: jeda sinkron pertama di Loop setelah start; default 5 detik.
	StartDelay time.Duration
	// GroupPause: jeda antar panggilan findGroupInfos agar tidak beruntun ke server WA; 0 = tanpa jeda.
	GroupPause time.Duration

	// FetchImage mengunduh foto profil dari URL (nil = foto profil tidak diunduh).
	FetchImage func(ctx context.Context, url string) (mime string, data []byte, err error)

	// Active melaporkan apakah ada agen yang sedang membuka aplikasi (mis. koneksi WebSocket aktif).
	// Dipakai ReadStatusLoop untuk memilih interval cepat/lambat; nil = dianggap selalu aktif.
	Active func() bool

	mu      sync.Mutex
	status  SyncStatus
	pending bool
	timer   *time.Timer
	lastRun time.Time // kapan sinkron penuh terakhir dimulai

	// Sinkron status baca dari HP (lihat sync_read.go).
	readMu      sync.Mutex
	readRunning bool
	readLast    time.Time
	readSeen    map[string]string // jid chat -> wa_message_id terakhir yang sudah diproses
}

func (s *Syncer) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s *Syncer) Status() SyncStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Syncer) baseContext() context.Context {
	if s.Context != nil {
		return s.Context
	}
	return context.Background()
}

// Start menjalankan sinkronisasi di latar belakang. false = sudah berjalan
// (satu putaran ulang dijadwalkan setelah yang berjalan selesai).
func (s *Syncer) Start() bool {
	if s.baseContext().Err() != nil {
		return false
	}
	s.mu.Lock()
	if s.status.Running {
		s.pending = true
		s.mu.Unlock()
		return false
	}
	s.status.Running = true
	s.lastRun = time.Now()
	s.mu.Unlock()
	go s.loop()
	return true
}

// Trigger dipanggil saat ada event perubahan dari webhook; ditunda sebentar dan digabung.
func (s *Syncer) Trigger() {
	if s.baseContext().Err() != nil {
		return
	}
	d := s.Debounce
	if d <= 0 {
		d = 8 * time.Second
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		return
	}
	if s.MinInterval > 0 && !s.lastRun.IsZero() {
		if wait := time.Until(s.lastRun.Add(s.MinInterval)); wait > d {
			d = wait
		}
	}
	s.timer = time.AfterFunc(d, func() {
		s.mu.Lock()
		s.timer = nil
		s.mu.Unlock()
		s.Start()
	})
}

// Loop menyinkronkan sesaat setelah start, lalu berkala.
func (s *Syncer) Loop(ctx context.Context, every time.Duration) {
	cleanup := func() {
		s.mu.Lock()
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
		}
		s.pending = false
		s.mu.Unlock()
	}
	delay := s.StartDelay
	if delay <= 0 {
		delay = 5 * time.Second
	}
	select {
	case <-time.After(delay):
	case <-ctx.Done():
		cleanup()
		return
	}
	s.Start()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			cleanup()
			return
		case <-t.C:
			s.Start()
		}
	}
}

func (s *Syncer) loop() {
	for {
		s.runOnce()
		s.mu.Lock()
		again := s.pending && s.baseContext().Err() == nil
		s.pending = false
		if !again {
			s.status.Running = false
		}
		s.mu.Unlock()
		if !again {
			return
		}
	}
}

func (s *Syncer) runOnce() {
	ctx, cancel := context.WithTimeout(s.baseContext(), 3*time.Minute)
	defer cancel()
	log := s.log()

	var errs []error
	var msgsN, groupsN, membersN, contactsN, picturesN int

	// 1. Tarik pesan terlewat terlebih dahulu agar downtime cepat terkejar walau grup/foto lambat.
	win := s.MessageWindow
	if win <= 0 {
		win = defaultMessageWindow
	}
	pages := s.MessagePages
	if pages <= 0 {
		pages = defaultMessagePages
	}
	mctx, mcancel := context.WithTimeout(ctx, 45*time.Second)
	msgs, merr := s.Gateway.FetchMessages(mctx, time.Now().UTC().Add(-win), pages)
	mcancel()
	if merr != nil {
		errs = append(errs, fmt.Errorf("pesan: %w", merr))
	}
	for i := len(msgs) - 1; i >= 0; i-- { // simpan terurut lama -> baru
		if ctx.Err() != nil {
			return
		}
		sv, err := s.Store.SaveMessage(ctx, msgs[i])
		if err != nil {
			errs = append(errs, fmt.Errorf("simpan pesan: %w", err))
			break
		}
		if sv.Inserted {
			msgsN++
			if s.OnMessage != nil {
				s.OnMessage(sv)
			}
		} else if sv.Edited && s.OnMessage != nil {
			s.OnMessage(sv)
		}
	}

	// 2. Grup dan kontak berdiri sendiri: kegagalan satu tidak menghentikan yang lain.
	gctx, gcancel := context.WithTimeout(ctx, 60*time.Second)
	groups, err := s.Gateway.FetchGroups(gctx)
	gcancel()
	syncedGroups := make(map[string]bool, len(groups))
	if err != nil {
		errs = append(errs, fmt.Errorf("grup: %w", err))
	} else if g, m, err := s.Store.SyncGroups(ctx, groups); err != nil {
		errs = append(errs, fmt.Errorf("simpan grup: %w", err))
		groupsN, membersN = g, m
	} else {
		groupsN, membersN = g, m
		for _, grp := range groups {
			if len(grp.Participants) > 0 {
				syncedGroups[grp.JID] = true
			}
		}
	}

	// Lengkapi detail per grup untuk grup di DB (mis. hasil restore) yang belum tersinkron atau terlewat di fetchAllGroups.
	if need, nerr := s.Store.GroupJIDsNeedingSync(ctx, maxGroupInfoPerRun); nerr != nil {
		errs = append(errs, fmt.Errorf("daftar grup: %w", nerr))
	} else {
		for _, gjid := range need {
			if syncedGroups[gjid] || ctx.Err() != nil {
				continue
			}
			if s.GroupPause > 0 {
				select {
				case <-time.After(s.GroupPause):
				case <-ctx.Done():
				}
			}
			dctx, dcancel := context.WithTimeout(ctx, 10*time.Second)
			grp, gerr := s.Gateway.FetchGroupInfo(dctx, gjid)
			dcancel()
			if gerr != nil || grp == nil {
				continue
			}
			if mn, serr := s.Store.SyncGroup(ctx, *grp); serr == nil {
				groupsN++
				membersN += mn
			}
		}
	}

	if ctx.Err() != nil {
		return
	}
	cctx, ccancel := context.WithTimeout(ctx, 60*time.Second)
	contacts, err := s.Gateway.FetchContacts(cctx)
	ccancel()
	if err != nil {
		errs = append(errs, fmt.Errorf("kontak: %w", err))
	} else if n, err := s.Store.UpsertContacts(ctx, contacts); err != nil {
		errs = append(errs, fmt.Errorf("simpan kontak: %w", err))
	} else {
		contactsN = n
	}

	if s.FetchImage != nil {
		pctx, pcancel := context.WithTimeout(ctx, 45*time.Second)
		picturesN = s.syncPictures(pctx)
		pcancel()
	}

	now := time.Now().UTC()
	st := SyncStatus{LastAt: &now, Messages: msgsN, Groups: groupsN, Members: membersN, Contacts: contactsN, Pictures: picturesN}
	if err := errors.Join(errs...); err != nil {
		st.LastError = err.Error()
		log.Warn("sinkron selesai dengan galat", "err", err,
			"pesan", msgsN, "grup", groupsN, "anggota", membersN, "kontak", contactsN, "foto", picturesN)
	} else {
		log.Info("sinkron selesai", "pesan", msgsN, "grup", groupsN, "anggota", membersN, "kontak", contactsN, "foto", picturesN)
	}

	s.mu.Lock()
	st.Running = s.status.Running
	s.status = st
	s.mu.Unlock()

	if msgsN > 0 {
		s.resetReadSeen()
		s.SyncReadStatus(ctx)
	}

	if s.OnDone != nil {
		s.OnDone()
	}
}

// syncPictures mengunduh foto profil yang belum ada/berubah (4 pekerja paralel).
// Kegagalan satu foto tidak menghentikan yang lain; URL yang gagal akan dicoba lagi
// pada sinkron berikutnya.
func (s *Syncer) syncPictures(ctx context.Context) int {
	saved := 0
	type pictureURLFetcher interface {
		FetchPictureURL(ctx context.Context, jid string) (string, error)
	}
	type personalPictureStore interface {
		PersonalJIDsWithoutPicture(ctx context.Context, limit int) ([]string, error)
	}
	if fetcher, ok := s.Gateway.(pictureURLFetcher); ok {
		if pstore, ok := s.Store.(personalPictureStore); ok {
			if jids, err := pstore.PersonalJIDsWithoutPicture(ctx, 40); err == nil {
				for _, jid := range jids {
					if ctx.Err() != nil {
						break
					}
					uCtx, uCancel := context.WithTimeout(ctx, 8*time.Second)
					url, uerr := fetcher.FetchPictureURL(uCtx, jid)
					uCancel()
					if uerr == nil && url != "" {
						fctx, cancel := context.WithTimeout(ctx, 20*time.Second)
						mime, data, ferr := s.FetchImage(fctx, url)
						cancel()
						if ferr == nil {
							sum := sha256.Sum256(data)
							if serr := s.Store.SavePicture(ctx, jid, mime, data, hex.EncodeToString(sum[:]), url); serr == nil {
								saved++
							}
						}
					}
					select {
					case <-time.After(150 * time.Millisecond):
					case <-ctx.Done():
						return saved
					}
				}
			}
		}
	}

	jobs, err := s.Store.PicturesToFetch(ctx, maxPicturesPerRun)
	if err != nil {
		s.log().Warn("daftar foto profil gagal", "err", err)
		return saved
	}
	var wg sync.WaitGroup
	ch := make(chan model.PictureJob)
	var mu sync.Mutex
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				fctx, cancel := context.WithTimeout(ctx, 25*time.Second)
				mime, data, err := s.FetchImage(fctx, j.URL)
				cancel()
				if err != nil {
					s.log().Debug("unduh foto profil gagal", "jid", j.JID, "err", err)
					continue
				}
				sum := sha256.Sum256(data)
				if err := s.Store.SavePicture(ctx, j.JID, mime, data, hex.EncodeToString(sum[:]), j.URL); err != nil {
					s.log().Warn("simpan foto profil gagal", "jid", j.JID, "err", err)
					continue
				}
				mu.Lock()
				saved++
				mu.Unlock()
			}
		}()
	}
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		ch <- j
	}
	close(ch)
	wg.Wait()
	return saved
}
