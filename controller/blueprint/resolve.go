package blueprint

import (
	"sort"
	"strings"

	"emperror.dev/errors"
	"github.com/apex/log"
)

// Resolve flattens mixin extends chains, applies matching defaults and blueprint
// includes, then runs completeness validation on each composed blueprint.
// Failed items are logged and omitted from the result.
func Resolve(raw *LoadResult) *LoadResult {
	if raw == nil {
		return &LoadResult{Errors: []LoadError{}}
	}

	rawByID := make(map[string]*Mixin, len(raw.Mixins))
	for _, m := range raw.Mixins {
		rawByID[m.Meta.ID] = m
	}

	resolvedByID := make(map[string]*Mixin, len(raw.Mixins))
	visiting := make(map[string]bool)
	var stack []string

	var resolveMixin func(id string) (*Mixin, error)
	resolveMixin = func(id string) (*Mixin, error) {
		if cached, ok := resolvedByID[id]; ok {
			return cached, nil
		}
		if visiting[id] {
			return nil, errors.Errorf("mixin inheritance cycle detected: %s", formatMixinCycle(stack, id))
		}
		rawMixin, ok := rawByID[id]
		if !ok {
			return nil, errors.Errorf("unknown mixin %q", id)
		}

		visiting[id] = true
		stack = append(stack, id)
		defer func() {
			stack = stack[:len(stack)-1]
			delete(visiting, id)
		}()

		var acc *Mixin
		for _, parentID := range rawMixin.Extends {
			parent, err := resolveMixin(parentID)
			if err != nil {
				return nil, err
			}
			acc = mergeMixinOverlay(acc, parent)
		}

		self := &Mixin{
			Server:      rawMixin.Server,
			State:       rawMixin.State,
			Annotations: rawMixin.Annotations,
		}
		acc = mergeMixinOverlay(acc, self)
		if acc == nil {
			acc = &Mixin{}
		}
		acc.Meta = rawMixin.Meta
		acc.Extends = append([]string(nil), rawMixin.Extends...)

		resolvedByID[id] = acc
		return acc, nil
	}

	out := &LoadResult{Errors: append([]LoadError{}, raw.Errors...)}

	for _, m := range raw.Mixins {
		resolved, err := resolveMixin(m.Meta.ID)
		if err != nil {
			log.WithField("mixin", m.Meta.ID).Errorf("Failed to resolve mixin: %v", err)
			out.addError("mixin", m.Meta.ID, m.sourcePath, err.Error())
			continue
		}
		out.Mixins = append(out.Mixins, resolved)
	}

	validDefaults := make([]*Defaults, 0, len(raw.Defaults))
	for _, d := range raw.Defaults {
		if d == nil {
			continue
		}
		if err := d.Meta.Validate(); err != nil {
			log.WithField("defaults", d.Meta.ID).Errorf("Failed to resolve defaults: %v", err)
			out.addError("defaults", d.Meta.ID, d.sourcePath, err.Error())
			continue
		}
		if d.Server != nil && (strings.TrimSpace(d.Server.Software) != "" || strings.TrimSpace(d.Server.Version) != "") {
			err := errors.New("defaults cannot set server.software or server.version")
			log.WithField("defaults", d.Meta.ID).Errorf("Failed to resolve defaults: %v", err)
			out.addError("defaults", d.Meta.ID, d.sourcePath, err.Error())
			continue
		}
		validDefaults = append(validDefaults, d)
		out.Defaults = append(out.Defaults, d)
	}

	for _, bp := range raw.Blueprints {
		resolved, err := resolveBlueprint(bp, resolvedByID, validDefaults)
		if err != nil {
			log.WithField("blueprint", bp.Meta.ID).Errorf("Failed to resolve blueprint: %v", err)
			out.addError("blueprint", bp.Meta.ID, bp.sourcePath, err.Error())
			continue
		}
		out.Blueprints = append(out.Blueprints, resolved)
	}

	return out
}

// formatMixinCycle returns the cycle path, e.g. "a -> b -> a".
func formatMixinCycle(stack []string, id string) string {
	start := 0
	for i, s := range stack {
		if s == id {
			start = i
			break
		}
	}
	parts := make([]string, 0, len(stack)-start+1)
	parts = append(parts, stack[start:]...)
	parts = append(parts, id)
	return strings.Join(parts, " -> ")
}

func resolveBlueprint(bp *Blueprint, mixins map[string]*Mixin, defaults []*Defaults) (*Blueprint, error) {
	out := &Blueprint{
		Meta:     bp.Meta,
		Includes: append([]string(nil), bp.Includes...),
		Persists: bp.Persists,
	}

	softwareID, version, err := peekBlueprintIdentity(bp, mixins)
	if err != nil {
		return nil, err
	}

	applied := matchingDefaults(defaults, softwareID, version, bp.Meta.Type)

	var server *Server
	var state *State
	var annotations map[string]interface{}

	appliedIDs := make([]string, 0, len(applied))
	for _, d := range applied {
		server = mergeServer(server, d.Server)
		state = mergeStates(state, d.State)
		annotations = mergeAnnotations(annotations, d.Annotations)
		appliedIDs = append(appliedIDs, d.Meta.ID)
	}

	for _, id := range bp.Includes {
		m, ok := mixins[id]
		if !ok {
			return nil, errors.Errorf("includes unknown mixin %q", id)
		}
		server = mergeServer(server, m.Server)
		state = mergeStates(state, m.State)
		annotations = mergeAnnotations(annotations, m.Annotations)
	}

	server = mergeServer(server, bp.Server)
	state = mergeStates(state, bp.State)
	annotations = mergeAnnotations(annotations, bp.Annotations)

	if server == nil {
		return nil, errors.New("missing required section: server")
	}
	if err := server.Validate(); err != nil {
		return nil, errors.WithMessage(err, "server")
	}
	if state != nil {
		if err := state.Validate(); err != nil {
			return nil, err
		}
	}

	out.Server = server
	out.State = state
	out.Annotations = annotations
	if len(appliedIDs) > 0 {
		out.Defaults = appliedIDs
	}
	return out, nil
}

func peekBlueprintIdentity(bp *Blueprint, mixins map[string]*Mixin) (softwareID, version string, err error) {
	var server *Server
	for _, id := range bp.Includes {
		m, ok := mixins[id]
		if !ok {
			return "", "", errors.Errorf("includes unknown mixin %q", id)
		}
		server = mergeServer(server, m.Server)
	}
	server = mergeServer(server, bp.Server)
	if server == nil {
		return "", "", nil
	}
	return strings.ToLower(server.Software), server.Version, nil
}

func matchingDefaults(defaults []*Defaults, softwareID, version, typ string) []*Defaults {
	matched := make([]*Defaults, 0, len(defaults))
	for _, d := range defaults {
		if d.matches(softwareID, version, typ) {
			matched = append(matched, d)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		si, sj := matched[i].Meta.Match.specificity(), matched[j].Meta.Match.specificity()
		if si != sj {
			return si < sj
		}
		return matched[i].Meta.ID < matched[j].Meta.ID
	})
	return matched
}
