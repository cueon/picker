package place

// Region is a place on the map we can read the weather for and GenRank.com
// measures regional questions in.
type Region struct {
	Slug string  `json:"slug"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

// Kind is a kind of place GenRank.com measures per region.
type Kind struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Indoor is our own call: a cafe is indoors, a campsite is not. The weather
	// decides which kinds are shown first, so the page says it is our rule.
	Indoor bool `json:"indoor"`
}

// Kinds are the kinds of place we show, in the order they are listed when the
// weather says nothing either way.
var Kinds = []Kind{
	{Key: "places-cafes", Label: "카페", Indoor: true},
	{Key: "places-study-cafes", Label: "스터디카페", Indoor: true},
	{Key: "places-campsites", Label: "캠핑장", Indoor: false},
	{Key: "places-golf-courses", Label: "골프장", Indoor: false},
}

// KindByKey returns the kind with that key.
func KindByKey(key string) (Kind, bool) {
	for _, k := range Kinds {
		if k.Key == key {
			return k, true
		}
	}
	return Kind{}, false
}

// Keys lists the keys of Kinds.
func Keys() []string {
	out := make([]string, 0, len(Kinds))
	for _, k := range Kinds {
		out = append(out, k.Key)
	}
	return out
}
