package app

import (
	"github.com/espresso20/cyber-patchwire/internal/compat"
	"github.com/espresso20/cyber-patchwire/internal/config"
)

// Compat implements Backend.
func (r *Real) Compat() *compat.Service {
	svc := compat.NewService(r.P)
	svc.URL, svc.Insecure = r.CompatURL, r.CompatInsecure
	svc.Offline = !r.CompatOnline && r.CompatURL == ""
	return svc
}

// CompatRefresh implements Backend.
func (r *Real) CompatRefresh() bool { return r.P.CompatRefresh }

// SetCompatRefresh implements Backend.
func (r *Real) SetCompatRefresh(on bool) error {
	if err := config.SaveCompatRefresh(r.P, on); err != nil {
		return err
	}
	r.P.CompatRefresh = on
	return nil
}

func (unavailable) Compat() *compat.Service       { return nil }
func (unavailable) CompatRefresh() bool           { return false }
func (u unavailable) SetCompatRefresh(bool) error { return u.err }
