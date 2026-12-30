package gui

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"sort"

	"github.com/XYZ1024-alt/Sparrow/internal/sessions"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
	"github.com/XYZ1024-alt/Sparrow/internal/usage"
)

type readAgentJSON struct {
	Agent string `json:"agent"`
	Name  string `json:"name"`
	Icon  string `json:"icon"`
	On    bool   `json:"on"`
	New   bool   `json:"new,omitempty"`
}

type readsJSON struct {
	Asked   bool            `json:"asked"`
	All     bool            `json:"all"`
	Found   []readAgentJSON `json:"found"`
	Gateway bool            `json:"gateway,omitempty"`
}

func readsNow() readsJSON {
	r := sessions.SettleReads()
	if s := settings.Shared().SessionReads; s != nil {
		r = s
	}
	out := readsJSON{Found: []readAgentJSON{}}
	if r != nil {
		out.Asked, out.All = r.Asked, r.All
	}
	agents := sessions.Found()
	here := slices.Clone(agents)
	if r != nil {
		for a := range r.Agents {
			if !slices.Contains(agents, a) {
				agents = append(agents, a)
			}
		}
	}
	for _, a := range agents {
		j := readAgentJSON{Agent: a, Name: a, Icon: "generic", On: r.Reads(a)}
		if r != nil && r.Asked && !j.On {
			j.New = !r.Kept[a] && slices.Contains(here, a)
		}
		if k, ok := usage.FindKnownAgent(a); ok {
			j.Name = cmp.Or(k.Name, k.ID)
			j.Icon = cmp.Or(k.Icon, "generic")
		}
		out.Found = append(out.Found, j)
	}
	sort.SliceStable(out.Found, func(i, j int) bool { return out.Found[i].Name < out.Found[j].Name })
	return out
}

func sessionReadsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sessions/reads", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, readsNow())
	})
	mux.HandleFunc("POST /api/sessions/reads", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			All    *bool           `json:"all"`
			Agents map[string]bool `json:"agents"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 16384)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := sessions.SetReads(in.All, in.Agents); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, readsNow())
	})
}
