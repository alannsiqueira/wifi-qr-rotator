package router

import (
	"fmt"
	"sort"
	"strings"
)

type DriverMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"` // "operadora" | "varejo" | "manual"
	Maturity    string `json:"maturity"` // "stable" | "beta"
	DefaultUser string `json:"default_user"`
	NeedsLogin  bool   `json:"needs_login"`
	Description string `json:"description"`
}

type RouterDriver interface {
	Meta() DriverMeta
	ListSSIDs() ([]SSIDInfo, error)
	RotatePassword(opts RotateOptions) (*RotateResult, error)
}

type DriverFactory func(ip, username, password string) (RouterDriver, error)

type registeredDriver struct {
	meta    DriverMeta
	factory DriverFactory
	order   int
}

var registry = map[string]registeredDriver{}

func Register(order int, meta DriverMeta, factory DriverFactory) {
	registry[meta.ID] = registeredDriver{
		meta:    meta,
		factory: factory,
		order:   order,
	}
}

func ListDrivers() []DriverMeta {
	items := make([]registeredDriver, 0, len(registry))
	for _, r := range registry {
		items = append(items, r)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].order != items[j].order {
			return items[i].order < items[j].order
		}
		return items[i].meta.Name < items[j].meta.Name
	})
	out := make([]DriverMeta, 0, len(items))
	for _, it := range items {
		out = append(out, it.meta)
	}
	return out
}

func GetDriverMeta(id string) (DriverMeta, bool) {
	id = normalizeModelID(id)
	r, ok := registry[id]
	return r.meta, ok
}

func NewDriver(modelID, ip, username, password string) (RouterDriver, error) {
	id := normalizeModelID(modelID)
	r, ok := registry[id]
	if !ok {
		return nil, fmt.Errorf("modelo de roteador desconhecido: %q", modelID)
	}
	return r.factory(ip, username, password)
}

func normalizeModelID(id string) string {
	s := strings.ToLower(strings.TrimSpace(id))
	if s == "" {
		return "zte_f6201b"
	}
	return s
}
