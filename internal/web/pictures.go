package web

import (
	"net/http"
	"slices"
	"strconv"

	"vehicledetector/internal/store"
)

const pageSize = 60

func (s *Server) pictureList(w http.ResponseWriter, r *http.Request) {
	marked := r.URL.Query().Get("marked") == "1"
	all, err := s.Store.Pictures(marked)
	if err != nil {
		s.fail(w, err)
		return
	}
	slices.Reverse(all) // newest first
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = max(0, min(page, max(0, len(all)-1)/pageSize))
	data := map[string]any{
		"Marked":   marked,
		"Total":    len(all),
		"Pictures": all[page*pageSize : min(len(all), (page+1)*pageSize)],
		"Newer":    page - 1,
		"Older":    -1,
	}
	if (page+1)*pageSize < len(all) {
		data["Older"] = page + 1
	}
	s.render(w, "pictures.html", data)
}

type spotView struct {
	Index      int
	Name       string
	Mark       store.Mark
	Keys       [3]string
	X, Y, W, H float64
}

func (s *Server) picturePage(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.Picture(r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	keys := [2][3]string{{"q", "w", "e"}, {"a", "s", "d"}}
	var spots []spotView
	for i, v := range s.Vehicles {
		spots = append(spots, spotView{
			Index: i + 1, Name: v.Name, Mark: p.Marks[i], Keys: keys[i],
			X: v.Spot.X * 100, Y: v.Spot.Y * 100, W: v.Spot.W * 100, H: v.Spot.H * 100,
		})
	}
	s.render(w, "mark.html", map[string]any{
		"Picture":      p,
		"Spots":        spots,
		"Marks":        []store.Mark{store.Occupied, store.Empty, store.Unclear},
		"SpotsChanged": p.SpotHash != store.SpotHash(s.Vehicles),
	})
}

func (s *Server) pictureImage(w http.ResponseWriter, r *http.Request) {
	path, err := s.Store.ImagePath(r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(w, r, path)
}

// next sends the operator to the oldest unmarked picture.
func (s *Server) next(w http.ResponseWriter, r *http.Request) {
	target := "/pictures"
	if unmarked, err := s.Store.Pictures(false); err == nil && len(unmarked) > 0 {
		target = "/pictures/" + unmarked[0].ID
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) pictureMarks(w http.ResponseWriter, r *http.Request) {
	marks := [2]store.Mark{store.Mark(r.PostFormValue("mark1")), store.Mark(r.PostFormValue("mark2"))}
	for _, m := range marks {
		if m != "" && m != store.Occupied && m != store.Empty && m != store.Unclear {
			http.Error(w, "invalid mark", http.StatusBadRequest)
			return
		}
	}
	if err := s.Store.SetMarks(r.PathValue("id"), marks); err != nil {
		s.fail(w, err)
		return
	}
	s.next(w, r)
}

func (s *Server) pictureDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Delete(r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	s.next(w, r)
}
