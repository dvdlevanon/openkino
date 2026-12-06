package provider

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
)

// Registry knows the providers compiled into the binary.
type Registry struct {
	factories map[string]Factory
}

// NewRegistry makes a registry of the given factories.
func NewRegistry(factories ...Factory) (*Registry, error) {
	r := &Registry{factories: map[string]Factory{}}
	for _, f := range factories {
		switch {
		case f.Name == "" || f.New == nil:
			return nil, fmt.Errorf("provider %q: factory needs a name and New", f.Name)
		case r.factories[f.Name].Name != "":
			return nil, fmt.Errorf("provider %q is registered twice", f.Name)
		}
		for _, c := range f.Caps {
			if !slices.Contains(Capabilities, c) {
				return nil, fmt.Errorf("provider %q: unknown capability %q", f.Name, c)
			}
		}
		r.factories[f.Name] = f
	}
	return r, nil
}

// Names lists the registered providers, sorted.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.factories))
	for n := range r.factories {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// Check reports problems with a "providers:" config (capability → names in
// priority order) without creating anything: unknown providers, and
// providers listed for a capability they don't have.
func (r *Registry) Check(providers map[string][]string) []string {
	var problems []string
	for _, c := range Capabilities {
		for i, name := range providers[c] {
			f, ok := r.factories[name]
			switch {
			case !ok:
				problems = append(problems, fmt.Sprintf("providers.%s[%d]: unknown provider %q (this build has: %s)",
					c, i, name, strings.Join(r.Names(), ", ")))
			case !slices.Contains(f.Caps, c):
				problems = append(problems, fmt.Sprintf("providers.%s[%d]: %q has no %s (it has: %s)",
					c, i, name, c, strings.Join(f.Caps, ", ")))
			}
		}
	}
	return problems
}

// Set holds one chain per capability. Each chain is itself a provider of that
// capability, so callers don't know there is more than one.
type Set struct {
	Metadata  MetadataProvider
	Artwork   ArtworkProvider
	People    PeopleProvider
	Subtitles SubtitleProvider
	Lists     ListProvider
	Curated   CuratedProvider
	Trivia    TriviaProvider
	Bios      BioProvider
}

// Build creates the providers named in a "providers:" config, each once even
// when it serves several capabilities, and chains them in priority order.
// deps returns what the named provider gets.
func (r *Registry) Build(providers map[string][]string, deps func(name string) Deps, logger *slog.Logger) (*Set, error) {
	if problems := r.Check(providers); len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	made := map[string]Provider{}
	get := func(name string) (Provider, error) {
		if p, ok := made[name]; ok {
			return p, nil
		}
		p, err := r.factories[name].New(deps(name))
		if err != nil {
			return nil, fmt.Errorf("provider %s: %w", name, err)
		}
		made[name] = p
		return p, nil
	}

	var set Set
	var err error
	var meta []MetadataProvider
	var art []ArtworkProvider
	var people []PeopleProvider
	var subs []SubtitleProvider
	var lists []ListProvider
	var curated []CuratedProvider
	var trivia []TriviaProvider
	var bios []BioProvider
	for _, c := range Capabilities {
		for _, name := range providers[c] {
			p, gerr := get(name)
			if gerr != nil {
				return nil, gerr
			}
			switch c {
			case CapMetadata:
				meta, err = appendAs(meta, p, c)
			case CapArtwork:
				art, err = appendAs(art, p, c)
			case CapPeople:
				people, err = appendAs(people, p, c)
			case CapSubtitles:
				subs, err = appendAs(subs, p, c)
			case CapLists:
				lists, err = appendAs(lists, p, c)
			case CapCurated:
				curated, err = appendAs(curated, p, c)
			case CapTrivia:
				trivia, err = appendAs(trivia, p, c)
			case CapBios:
				bios, err = appendAs(bios, p, c)
			}
			if err != nil {
				return nil, err
			}
		}
	}
	set.Metadata = &MetadataChain{chain[MetadataProvider]{list: meta, cap: CapMetadata, log: logger}}
	set.Artwork = &ArtworkChain{chain[ArtworkProvider]{list: art, cap: CapArtwork, log: logger}}
	set.People = &PeopleChain{chain[PeopleProvider]{list: people, cap: CapPeople, log: logger}}
	set.Subtitles = &SubtitleChain{chain[SubtitleProvider]{list: subs, cap: CapSubtitles, log: logger}}
	set.Lists = &ListChain{chain[ListProvider]{list: lists, cap: CapLists, log: logger}}
	set.Curated = &CuratedChain{chain[CuratedProvider]{list: curated, cap: CapCurated, log: logger}}
	set.Trivia = &TriviaChain{chain[TriviaProvider]{list: trivia, cap: CapTrivia, log: logger}}
	set.Bios = &BioChain{chain[BioProvider]{list: bios, cap: CapBios, log: logger}}
	return &set, nil
}

func appendAs[T Provider](list []T, p Provider, capability string) ([]T, error) {
	t, ok := p.(T)
	if !ok {
		return nil, fmt.Errorf("provider %s says it has %s but does not implement it", p.Name(), capability)
	}
	return append(list, t), nil
}
