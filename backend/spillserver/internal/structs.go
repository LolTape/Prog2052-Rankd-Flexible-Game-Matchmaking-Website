package internal 

type Manager struct {
	client ClientList
	sync.RWMutex
}


type Client struct {
	//
	connection *websocket.Conn
	manager *Manager
}