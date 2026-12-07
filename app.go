package main

import "sync"

// App wires the store and the connection hub together for the bound
// services.
type App struct {
	dir    string
	store  *Store
	hub    *Hub
	agents *AgentHub

	logMu sync.Mutex
}

// NewApp opens the app's data directory.
func NewApp(dir string) (*App, error) {
	store, err := OpenStore(dir)
	if err != nil {
		return nil, err
	}
	a := &App{dir: dir, store: store, hub: NewHub(store)}
	a.agents = NewAgentHub(store)
	return a, nil
}

// Close drops every connection.
func (a *App) Close() {
	if a.agents != nil {
		a.agents.Close()
	}
	a.hub.DisconnectAll()
}
