package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"wallet/internal/auth"
	"wallet/internal/wallet"
)

type server struct {
	auth *auth.Service
	shop *wallet.Repo
}

func New(a *auth.Service, shop *wallet.Repo) http.Handler {
	s := server{a, shop}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth", s.login)
	mux.HandleFunc("GET /api/info", s.protected(s.info))
	mux.HandleFunc("POST /api/sendCoin", s.protected(s.transfer))
	mux.HandleFunc("GET /api/buy/{item}", s.protected(s.buy))
	// ServeMux по умолчанию направляет HEAD в обработчик GET.
	mux.HandleFunc("HEAD /api/buy/{item}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
	})
	return mux
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		return auth.ErrInput
	}
	return nil
}

func (s server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &req); err != nil {
		respond(w, nil, err)
		return
	}
	token, err := s.auth.Login(r.Context(), req.Username, req.Password)
	respond(w, map[string]string{"token": token}, err)
}

func (s server) protected(next func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, ok := strings.Cut(r.Header.Get("Authorization"), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") {
			respond(w, nil, auth.ErrUnauthorized)
			return
		}
		id, err := s.auth.Verify(r.Context(), raw)
		if err != nil {
			respond(w, nil, err)
			return
		}
		next(w, r, id)
	}
}

func (s server) info(w http.ResponseWriter, r *http.Request, id int64) {
	info, err := s.shop.Info(r.Context(), id)
	respond(w, info, err)
}

func (s server) transfer(w http.ResponseWriter, r *http.Request, id int64) {
	var req struct {
		To     string `json:"toUser"`
		Amount int64  `json:"amount"`
	}
	err := decode(w, r, &req)
	if err == nil && strings.ContainsRune(req.To, 0) {
		err = wallet.ErrTransfer
	}
	if err == nil {
		err = s.shop.Transfer(r.Context(), id, req.To, req.Amount)
	}
	respond(w, nil, err)
}

func (s server) buy(w http.ResponseWriter, r *http.Request, id int64) {
	item := r.PathValue("item")
	if !utf8.ValidString(item) || strings.ContainsRune(item, 0) {
		respond(w, nil, wallet.ErrItem)
		return
	}
	respond(w, nil, s.shop.Buy(r.Context(), id, item))
}

func respond(w http.ResponseWriter, data any, err error) {
	w.Header().Set("Cache-Control", "no-store")
	if data == nil && err == nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	status := http.StatusOK
	if err != nil {
		message := err.Error()
		switch {
		case errors.Is(err, auth.ErrUnauthorized):
			status = http.StatusUnauthorized
		case errors.Is(err, auth.ErrInput), errors.Is(err, wallet.ErrTransfer),
			errors.Is(err, wallet.ErrFunds), errors.Is(err, wallet.ErrItem):
			status = http.StatusBadRequest
		default:
			slog.Error("request failed", "error", err)
			status, message = http.StatusInternalServerError, "internal server error"
		}
		data = map[string]string{"errors": message}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
