package routes_home

import (
	"aura/home"
	"aura/logging"
	"aura/utils/httpx"
	"net/http"
	"strconv"
)

// GetHome godoc
// @Summary      Get Dashboard
// @Description  The Dashboard: the numbers at the top, the last Auto Download check and what it downloaded, the newest downloads, and what was added to the main media server lately. New Sets is its own request.
// @Tags         Dashboard
// @Produce      json
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=home.Home}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/home [get]
func GetHome(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Dashboard", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	result, Err := home.Get(ctx)
	if Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	}
	httpx.SendResponse(w, ld, result)
}

// GetHomeNewSets godoc
// @Summary      Get Dashboard New Sets
// @Description  The sets made or updated on MediUX in the last 7 days, for items on the main media server that don't have them saved or had them saved before the update, or with scope=all every set. MediUX's feed is kept and read again in the background every 10 minutes, or right away with refresh.
// @Tags         Dashboard
// @Produce      json
// @Param        refresh         query  bool    false  "Read MediUX's feed now instead of using the kept copy"
// @Param        scope           query  string  false  "library (default) for your items, all for every set"  Enums(library, all)
// @Param        type            query  string  false  "Only sets of this type"  Enums(movie, show, collection)
// @Param        search          query  string  false  "Only sets whose item or set title has this text"
// @Param        not_in_library  query  bool    false  "Only sets for items not on the main media server"
// @Param        creator         query  string  false  "Only creators whose username has this text"
// @Param        saved           query  string  false  "Only sets saved for the item, for items saved with another set, or not saved"  Enums(saved, other_set, not_saved)
// @Param        status          query  string  false  "Only sets made in the last 7 days, or only older sets that were updated"  Enums(new, updated)
// @Param        favorites       query  bool    false  "Only sets by favorite creators"
// @Param        new_to_you      query  bool    false  "Only sets by creators you've never saved or downloaded from, who aren't favorites or followed on MediUX"
// @Param        one_per_creator query  bool    false  "Only each creator's first set, in the order asked for"
// @Param        library         query  string  false  "Only sets for items in this library of the main media server"
// @Param        newest_first    query  bool    false  "Newest first, without favorite creators first"
// @Param        page            query  int     false  "The page, from 1"
// @Param        per_page        query  int     false  "Sets on each page, 24 when not given, at most 100"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=home.NewSets}
// @Router       /api/home/new-sets [get]
func GetHomeNewSets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Dashboard New Sets", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	params := r.URL.Query()
	refresh := params.Get("refresh") == "true"
	page, _ := strconv.Atoi(params.Get("page"))
	perPage, _ := strconv.Atoi(params.Get("per_page"))
	query := home.NewSetsQuery{
		All:           params.Get("scope") == "all",
		Type:          params.Get("type"),
		NotInLibrary:  params.Get("not_in_library") == "true",
		Creator:       params.Get("creator"),
		Search:        params.Get("search"),
		Saved:         params.Get("saved"),
		Status:        params.Get("status"),
		Favorites:     params.Get("favorites") == "true",
		NewToYou:      params.Get("new_to_you") == "true",
		OnePerCreator: params.Get("one_per_creator") == "true",
		Library:       params.Get("library"),
		NewestFirst:   params.Get("newest_first") == "true",
		Page:          page,
		PerPage:       min(perPage, 100),
	}
	httpx.SendResponse(w, ld, home.GetNewSets(ctx, refresh, query))
}

// GetHomeRecommendedSets godoc
// @Summary      Get Dashboard Recommended Sets
// @Description  Sets on MediUX with images of the types your saved items are missing: types a saved set selects, and the Download Defaults no saved set selects, that no saved set for the item has an image of. Only types the main media server takes count. Check Items for New Sets/Images finds them, and Check MediUX for Updated Sets checks the movies and shows of updated sets again. Sets saved, types filled or creators hidden since then are left out. Favorite creators come first, then the sets that fill the most types, then the newest. Each set's image is one of the missing type: the image_type filter's, or the first it fills.
// @Tags         Dashboard
// @Produce      json
// @Param        library     query  string  false  "Only items in this library of the main media server"
// @Param        image_type  query  string  false  "Only sets that fill this image type"  Enums(poster, backdrop, logo, square_art, thumb, season_poster, season_backdrop, titlecard)
// @Param        type        query  string  false  "Only sets of this type"  Enums(movie, show, collection)
// @Param        creator     query  string  false  "Only creators whose username has this text"
// @Param        search      query  string  false  "Only sets whose item or set title has this text"
// @Param        favorites   query  bool    false  "Only sets by favorite creators"
// @Param        watched     query  bool    false  "Only items with Notify on New Sets on"
// @Param        dismissed   query  bool    false  "Only the dismissed sets, which are otherwise left out"
// @Param        sort        query  string  false  "title keeps each item's sets together, by item title. Otherwise favorite creators come first."  Enums(title)
// @Param        page        query  int     false  "The page, from 1"
// @Param        per_page    query  int     false  "Sets on each page, 24 when not given, at most 100"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=home.RecommendedSets}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/home/recommended-sets [get]
func GetHomeRecommendedSets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Dashboard Recommended Sets", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	params := r.URL.Query()
	page, _ := strconv.Atoi(params.Get("page"))
	perPage, _ := strconv.Atoi(params.Get("per_page"))
	result, Err := home.GetRecommendedSets(ctx, home.RecommendedSetsQuery{
		Library:   params.Get("library"),
		ImageType: params.Get("image_type"),
		SetType:   params.Get("type"),
		Creator:   params.Get("creator"),
		Search:    params.Get("search"),
		Favorites: params.Get("favorites") == "true",
		Watched:   params.Get("watched") == "true",
		Dismissed: params.Get("dismissed") == "true",
		Sort:      params.Get("sort"),
		Page:      page,
		PerPage:   min(perPage, 100),
	})
	if Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	}
	httpx.SendResponse(w, ld, result)
}
