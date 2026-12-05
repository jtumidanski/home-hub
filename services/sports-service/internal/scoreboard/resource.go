package scoreboard

import (
	"errors"
	"net/http"
	"strconv"
	"time"
	_ "time/tzdata"

	"github.com/gorilla/mux"
	"github.com/jtumidanski/api2go/jsonapi"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/shared/go/server"
)

func InitializeRoutes(svc *Service) func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
	return func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
		rh := server.RegisterHandler(l)(si)
		api.HandleFunc("/sports/nfl/scoreboard", rh("GetNflScoreboard", scoreboardHandler(svc))).Methods(http.MethodGet)
	}
}

var errTogether = errors.New("season, seasonType and week must be supplied together")

// parseRequest validates the optional season/seasonType/week query params.
// All three or none must be present.
func parseRequest(r *http.Request, now time.Time) (Request, error) {
	q := r.URL.Query()
	sStr, tStr, wStr := q.Get("season"), q.Get("seasonType"), q.Get("week")
	if sStr == "" && tStr == "" && wStr == "" {
		return Request{}, nil
	}
	if sStr == "" || tStr == "" || wStr == "" {
		return Request{}, invalid(errTogether.Error())
	}
	season, err := strconv.Atoi(sStr)
	if err != nil {
		return Request{}, invalid("season must be an integer")
	}
	seasonType, err := strconv.Atoi(tStr)
	if err != nil {
		return Request{}, invalid("seasonType must be an integer")
	}
	week, err := strconv.Atoi(wStr)
	if err != nil {
		return Request{}, invalid("week must be an integer")
	}

	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.UTC
	}
	nowYear := now.In(loc).Year()

	if seasonType < 1 || seasonType > 3 {
		return Request{}, invalid("seasonType must be 1, 2 or 3")
	}
	if week < 1 || week > 30 {
		return Request{}, invalid("week must be between 1 and 30")
	}
	if season < 2000 || season > nowYear+1 {
		return Request{}, invalid("season is out of range")
	}
	return Request{Ref: &WeekRef{Season: season, SeasonType: seasonType, Week: week}}, nil
}

type invalidRequestError struct{ detail string }

func invalid(detail string) error { return invalidRequestError{detail: detail} }

func (e invalidRequestError) Error() string { return e.detail }
func (e invalidRequestError) Is(target error) bool {
	return target == ErrInvalidRequest
}

func scoreboardHandler(svc *Service) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			req, err := parseRequest(r, svc.Now())
			if err != nil {
				server.WriteError(w, http.StatusBadRequest, "Invalid Parameters", err.Error())
				return
			}

			res, err := NewProcessor(d.Logger(), r.Context(), svc).Get(req)
			if err != nil {
				switch {
				case errors.Is(err, ErrInvalidRequest):
					server.WriteError(w, http.StatusBadRequest, "Invalid Parameters", err.Error())
				case errors.Is(err, ErrWeekNotFound):
					server.WriteError(w, http.StatusNotFound, "Week Not Found", "The requested week is not in the NFL calendar.")
				case errors.Is(err, ErrUpstream):
					d.Logger().WithError(err).Error("Scoreboard upstream failure.")
					server.WriteError(w, http.StatusBadGateway, "Scores Unavailable", "Unable to retrieve scores. Please try again later.")
				default:
					d.Logger().WithError(err).Error("Failed to get scoreboard.")
					server.WriteError(w, http.StatusInternalServerError, "Internal Server Error", "An unexpected error occurred.")
				}
				return
			}

			rest, err := Transform(res)
			if err != nil {
				d.Logger().WithError(err).Error("Creating REST model.")
				server.WriteError(w, http.StatusInternalServerError, "Internal Server Error", "An unexpected error occurred.")
				return
			}
			server.MarshalResponse[RestModel](d.Logger())(w)(c.ServerInformation())(map[string][]string{})(rest)
		}
	}
}
