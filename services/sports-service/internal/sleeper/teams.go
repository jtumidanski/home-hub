package sleeper

// espnToSleeper maps ESPN team abbreviations to Sleeper URL tokens.
// ESPN uses WSH for Washington; Sleeper uses "was". WAS is kept defensively.
var espnToSleeper = map[string]string{
	"ARI": "ari", "ATL": "atl", "BAL": "bal", "BUF": "buf",
	"CAR": "car", "CHI": "chi", "CIN": "cin", "CLE": "cle",
	"DAL": "dal", "DEN": "den", "DET": "det", "GB": "gb",
	"HOU": "hou", "IND": "ind", "JAX": "jax", "KC": "kc",
	"LAC": "lac", "LAR": "lar", "LV": "lv", "MIA": "mia",
	"MIN": "min", "NE": "ne", "NO": "no", "NYG": "nyg",
	"NYJ": "nyj", "PHI": "phi", "PIT": "pit", "SEA": "sea",
	"SF": "sf", "TB": "tb", "TEN": "ten",
	"WSH": "was",
	"WAS": "was",
}
