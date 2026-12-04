package api

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"wa-ticketing/internal/importer"
	"wa-ticketing/internal/model"
	"wa-ticketing/internal/realtime"
)

const maxImportBytes = 2 << 20

func (s *Server) serviceErr(w http.ResponseWriter, err error, what string) {
	switch {
	case errors.Is(err, model.ErrNotFound):
		writeErr(w, http.StatusNotFound, "data tidak ditemukan")
	case errors.Is(err, model.ErrBadService):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, model.ErrDuplicateCode):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		s.ticketErr(w, err, what)
	}
}

func pathID(w http.ResponseWriter, r *http.Request, name, label string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		writeErr(w, http.StatusBadRequest, "id "+label+" tidak valid")
		return 0, false
	}
	return id, true
}

type serviceBody struct {
	Customer  string `json:"customer"`
	PICName   string `json:"pic_name"`
	PICPhone  string `json:"pic_phone"`
	Code      string `json:"code"`
	Kind      string `json:"kind"`
	Bandwidth string `json:"bandwidth"`
	Location  string `json:"location"`
	IPAddress string `json:"ip_address"`
	Device    string `json:"device"`
	Notes       string    `json:"notes"`
	Active      *bool     `json:"active"`
	DeviceHosts *[]string `json:"device_hosts"`
}

func (b serviceBody) input() model.ServiceInput {
	return model.ServiceInput{Customer: trim(b.Customer), PICName: trim(b.PICName), PICPhone: trim(b.PICPhone),
		Code: trim(b.Code), Kind: trim(b.Kind), Bandwidth: trim(b.Bandwidth), Location: trim(b.Location),
		IPAddress: trim(b.IPAddress), Device: trim(b.Device), Notes: trim(b.Notes), Active: b.Active,
		DeviceHosts: b.DeviceHosts}
}

func (s *Server) handleCustomers(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	cs, err := s.Store.Customers(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		s.serviceErr(w, err, "daftar pelanggan gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"customers": cs})
}

func (s *Server) handleServices(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	ss, err := s.Store.ListServices(r.Context(), r.URL.Query().Get("q"), int64Param(r, "customer_id"),
		r.URL.Query().Get("inactive") == "1", intParam(r, "limit", 200, 1, 500))
	if err != nil {
		s.serviceErr(w, err, "daftar layanan gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": ss})
}

func (s *Server) saveService(w http.ResponseWriter, r *http.Request, id int64, status int) {
	var b serviceBody
	if !readJSON(w, r, &b) {
		return
	}
	in := b.input()
	if msg := importer.ValidateService(in); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	sv, err := s.Store.SaveService(r.Context(), id, in)
	if err != nil {
		s.serviceErr(w, err, "simpan layanan gagal")
		return
	}
	s.Hub.Publish(realtime.Event{Type: "chats"}) // chip layanan di daftar chat
	writeJSON(w, status, sv)
}

func (s *Server) handleServiceCreate(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	s.saveService(w, r, 0, http.StatusCreated)
}

func (s *Server) handleServiceUpdate(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := pathID(w, r, "id", "layanan")
	if !ok {
		return
	}
	s.saveService(w, r, id, http.StatusOK)
}

// handleServiceImport: multipart (file CSV). ?dry_run=1 hanya memeriksa tanpa menyimpan.
func (s *Server) handleServiceImport(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if r.Header.Get("X-Requested-With") != "fetch" {
		writeErr(w, http.StatusForbidden, "header X-Requested-With wajib")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes+(64<<10))
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "harus multipart/form-data")
		return
	}
	var data []byte
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, http.StatusRequestEntityTooLarge, "unggahan terlalu besar atau rusak")
			return
		}
		if part.FormName() == "file" {
			data, err = io.ReadAll(io.LimitReader(part, maxImportBytes+1))
			if err != nil || len(data) > maxImportBytes {
				writeErr(w, http.StatusRequestEntityTooLarge, "berkas terlalu besar (maks 2 MB)")
				return
			}
		}
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "berkas CSV wajib dilampirkan (field 'file')")
		return
	}
	rows, lines, perr, err := importer.ParseServices(bytesReader(data))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	dry := r.URL.Query().Get("dry_run") == "1"
	res, err := s.Store.ImportServices(r.Context(), rows, lines, dry)
	if err != nil {
		s.serviceErr(w, err, "impor layanan gagal")
		return
	}
	// galat baris dari parser digabung dengan galat database, urut nomor baris
	for _, e := range perr {
		res.Errors = append(res.Errors, model.ImportRowError{Line: e.Line, Msg: e.Msg})
	}
	sortRowErrors(res.Errors)
	if !dry {
		s.Hub.Publish(realtime.Event{Type: "chats"})
	}
	writeJSON(w, http.StatusOK, res)
}

// ---- chat ----

func (s *Server) handleChatServices(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	ss, err := s.Store.ChatServices(r.Context(), id)
	if err != nil {
		s.serviceErr(w, err, "layanan chat gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": ss})
}

func (s *Server) handleChatServiceLink(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	var in struct {
		ServiceID int64 `json:"service_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.ServiceID < 1 {
		writeErr(w, http.StatusBadRequest, "service_id wajib")
		return
	}
	if err := s.Store.LinkChatService(r.Context(), id, in.ServiceID, a.ID); err != nil {
		s.serviceErr(w, err, "tautkan layanan gagal")
		return
	}
	s.Hub.Publish(realtime.Event{Type: "chats", ChatID: id})
	s.handleChatServices(w, r, a)
}

func (s *Server) handleChatServiceUnlink(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	sid, ok := pathID(w, r, "service", "layanan")
	if !ok {
		return
	}
	if err := s.Store.UnlinkChatService(r.Context(), id, sid); err != nil {
		s.serviceErr(w, err, "lepas layanan gagal")
		return
	}
	s.Hub.Publish(realtime.Event{Type: "chats", ChatID: id})
	s.handleChatServices(w, r, a)
}

// ---- tiket ----

func (s *Server) handleTicketServiceAdd(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	id, ok := ticketID(w, r)
	if !ok {
		return
	}
	var in struct {
		ServiceID int64 `json:"service_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.ServiceID < 1 {
		writeErr(w, http.StatusBadRequest, "service_id wajib")
		return
	}
	if err := s.Store.AddTicketService(r.Context(), id, in.ServiceID, a.ID); err != nil {
		s.serviceErr(w, err, "tautkan layanan ke tiket gagal")
		return
	}
	s.respondTicket(w, r, id)
}

func (s *Server) handleTicketServiceRemove(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	id, ok := ticketID(w, r)
	if !ok {
		return
	}
	sid, ok := pathID(w, r, "service", "layanan")
	if !ok {
		return
	}
	if err := s.Store.RemoveTicketService(r.Context(), id, sid, a.ID); err != nil {
		s.serviceErr(w, err, "lepas layanan dari tiket gagal")
		return
	}
	s.respondTicket(w, r, id)
}

func (s *Server) respondTicket(w http.ResponseWriter, r *http.Request, id int64) {
	t, err := s.Store.GetTicket(r.Context(), id)
	if err != nil {
		s.ticketErr(w, err, "ambil tiket gagal")
		return
	}
	s.publishTicketChange(t)
	writeJSON(w, http.StatusOK, t)
}

func trim(v string) string { return strings.TrimSpace(v) }

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

func sortRowErrors(es []model.ImportRowError) {
	sort.SliceStable(es, func(i, j int) bool { return es[i].Line < es[j].Line })
}
