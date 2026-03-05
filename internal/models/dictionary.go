package models

import "time"

// DictionaryEntry описывает одну запись словаря, которая реплицируется через LISTEN/NOTIFY.
type DictionaryEntry struct {
	ID        int64     `json:"id"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

