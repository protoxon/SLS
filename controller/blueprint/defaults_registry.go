package blueprint

import "sync"

type DefaultsRegistry struct {
	mutex    sync.RWMutex
	defaults map[string]*Defaults
}

// NewDefaultsRegistry returns a new defaults registry instance.
func NewDefaultsRegistry() *DefaultsRegistry {
	return &DefaultsRegistry{
		defaults: make(map[string]*Defaults),
	}
}

// Register adds a defaults document to the registry.
func (registry *DefaultsRegistry) Register(defaults *Defaults) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	registry.defaults[defaults.Meta.ID] = defaults
}

// RegisterAll adds a slice of defaults documents to the registry.
func (registry *DefaultsRegistry) RegisterAll(items []*Defaults) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	for _, item := range items {
		registry.defaults[item.Meta.ID] = item
	}
}

// Clear removes all defaults documents from the registry.
func (registry *DefaultsRegistry) Clear() {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	registry.defaults = make(map[string]*Defaults)
}

// ReplaceAll atomically replaces the entire registry with the provided defaults list.
func (registry *DefaultsRegistry) ReplaceAll(items []*Defaults) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	newMap := make(map[string]*Defaults, len(items))
	for _, item := range items {
		newMap[item.Meta.ID] = item
	}
	registry.defaults = newMap
}

// Get returns the defaults document with the given ID, or nil if not found.
func (registry *DefaultsRegistry) Get(id string) *Defaults {
	registry.mutex.RLock()
	defer registry.mutex.RUnlock()
	return registry.defaults[id]
}

// All returns a slice containing all defaults documents.
func (registry *DefaultsRegistry) All() []*Defaults {
	registry.mutex.RLock()
	defer registry.mutex.RUnlock()
	items := make([]*Defaults, len(registry.defaults))
	i := 0
	for _, item := range registry.defaults {
		items[i] = item
		i++
	}
	return items
}

// AllMeta returns a slice containing the Meta field of all registered defaults.
func (registry *DefaultsRegistry) AllMeta() []DefaultsMeta {
	registry.mutex.RLock()
	defer registry.mutex.RUnlock()

	metas := make([]DefaultsMeta, len(registry.defaults))
	i := 0
	for _, item := range registry.defaults {
		metas[i] = item.Meta
		i++
	}
	return metas
}
