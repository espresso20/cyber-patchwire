package app

import "github.com/espresso20/cyber-patchwire/internal/usersettings"

// CensorNudity implements Backend.
func (r *Real) CensorNudity() (bool, error) { return usersettings.ReadCensorNudity(r.P.UserData) }

// SetCensorNudity implements Backend.
func (r *Real) SetCensorNudity(censored bool) error {
	o := usersettings.Options{Running: r.SavesRunning}
	return o.SetCensorNudity(r.P.UserData, r.P.Repo, censored)
}

func (unavailable) CensorNudity() (bool, error) { return false, errNoGameOptions }
func (unavailable) SetCensorNudity(bool) error  { return errNoGameOptions }
