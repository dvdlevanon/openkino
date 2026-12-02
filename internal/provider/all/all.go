// Package all lists every provider compiled into openkino. Adding a provider
// is a new package under internal/provider plus one line here.
package all

import (
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/provider/imdb"
	"github.com/dvdlevanon/openkino/internal/provider/opensubtitles"
	"github.com/dvdlevanon/openkino/internal/provider/tmdb"
	"github.com/dvdlevanon/openkino/internal/provider/wikidata"
)

// Factories are the providers in this build.
func Factories() []provider.Factory {
	return []provider.Factory{
		tmdb.Factory,
		opensubtitles.Factory,
		imdb.Factory,
		wikidata.Factory,
	}
}

// Registry returns a registry of every provider in this build.
func Registry() *provider.Registry {
	r, err := provider.NewRegistry(Factories()...)
	if err != nil {
		panic("provider list: " + err.Error()) // a programming error, caught by the test
	}
	return r
}
