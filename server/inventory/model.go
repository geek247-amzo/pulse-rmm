package inventory

import "time"

type Item struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
	Total uint64 `json:"total_bytes,omitempty"`
	Free  uint64 `json:"free_bytes,omitempty"`
}

type Category struct {
	Status string `json:"status"`
	Source string `json:"source"`
	Items  []Item `json:"items"`
}

type Snapshot struct {
	Sessions  Category  `json:"sessions"`
	Privilege string    `json:"privilege,omitempty"`
	Disks     Category  `json:"disks"`
	At        time.Time `json:"collected_at"`
	Volumes   Category  `json:"volumes"`
	Software  Category  `json:"software"`
	Updates   Category  `json:"available_package_updates"`
}
