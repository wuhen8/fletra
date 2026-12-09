package core

import "sync"

// App wires the store and the connection hub together for the bound
// services.
type App struct {
	Dir    string
	Store  *Store
	Hub    *Hub
	Agents *AgentHub

	logMu sync.Mutex
}

// NewApp opens the app's data directory.
func NewApp(dir string) (*App, error) {
	store, err := OpenStore(dir)
	if err != nil {
		return nil, err
	}
	a := &App{Dir: dir, Store: store, Hub: NewHub(store)}
	a.Agents = NewAgentHub(store)
	return a, nil
}

// Close drops every connection.
func (a *App) Close() {
	if a.Agents != nil {
		a.Agents.Close()
	}
	a.Hub.DisconnectAll()
}
