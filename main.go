package main

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

type Client struct {
	connection net.Conn
	room       string
	username   string
}

var clients = make(map[*Client]bool)
var clientsMutex sync.Mutex

var rooms = make(map[string]map[*Client]bool)
var roomsMutex sync.Mutex

func main() {
	ln, err := net.Listen("tcp", "0.0.0.0:8080")
	if err != nil {
		panic(err)
	}
	fmt.Println("Server Running on Port 8080")

	for {
		conn, err := ln.Accept()
		if err != nil {
			fmt.Println("Error accepting connection: ", err)
			continue
		}
		go handleClientConnection(conn)
		fmt.Println("New client connected:", conn.RemoteAddr())
	}
}

func handleClientConnection(conn net.Conn) {
	clientsMutex.Lock()
	client := &Client{
		connection: conn,
		room:       "",
		username:   conn.RemoteAddr().String(),
	}
	clients[client] = true
	clientsMutex.Unlock()

	client.connection.Write([]byte("welcome. use '/create <room>' or '/join <room>'\n"))
	reader := bufio.NewReader(client.connection)

	for {
		msg, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println("connection terminated", client.connection.RemoteAddr())
			handleDisconnect(client)
			break
		}

		if strings.HasPrefix(msg, "/") {
			handleClientCommands(msg, client)
		} else {
			broadcastUserMessage(msg, client)
		}
	}
}

func handleDisconnect(client *Client) {
	client.connection.Close()

	clientsMutex.Lock()
	delete(clients, client)
	clientsMutex.Unlock()

	if client.room != "" {
		roomsMutex.Lock()
		delete(rooms[client.room], client)
		if len(rooms[client.room]) == 0 {
			delete(rooms, client.room)
		}
		roomsMutex.Unlock()
		broadcastSystemMessage(fmt.Sprintf("%s disconnected.\n", client.username), client.room)
	}
}

func handleClientCommands(msg string, client *Client) {
	msg = strings.TrimSpace(msg)

	parts := strings.SplitN(msg, " ", 2)
	command := parts[0]

	switch command {
	case "/create":
		roomName := parts[1]
		leaveRoom(client)

		roomsMutex.Lock()
		if _, exists := rooms[roomName]; exists {
			client.connection.Write([]byte("room already exists.\n"))
		} else {
			rooms[roomName] = make(map[*Client]bool)
			rooms[roomName][client] = true
			client.room = roomName
			client.connection.Write([]byte("room created and joined: " + roomName + "\n"))
		}
		roomsMutex.Unlock()
	case "/join":
		roomName := parts[1]
		leaveRoom(client)

		roomsMutex.Lock()
		if _, exists := rooms[roomName]; !exists {
			client.connection.Write([]byte("room does not exist.\n"))
			roomsMutex.Unlock()
			return
		}
		rooms[roomName][client] = true
		client.room = roomName
		roomsMutex.Unlock()
		broadcastSystemMessage(fmt.Sprintf("%s joined the room.\n", client.username), client.room)

	case "/leave":
		leaveRoom(client)

	case "/rooms":
		roomsMutex.Lock()
		if len(rooms) == 0 {
			client.connection.Write([]byte("no active rooms.\n"))
		} else {
			client.connection.Write([]byte("active rooms:\n"))
			for room := range rooms {
				client.connection.Write([]byte(room + "\n"))
			}
		}
		roomsMutex.Unlock()

	case "/users":
		if client.room == "" {
			client.connection.Write([]byte("you are not in a room\n"))
			return
		}
		roomsMutex.Lock()
		roomClients := rooms[client.room]
		roomsMutex.Unlock()

		clientsMutex.Lock()
		client.connection.Write([]byte("users in room: \n"))
		for otherClient := range roomClients {
			client.connection.Write([]byte(otherClient.username + "\n"))
		}
		clientsMutex.Unlock()

	case "/username":
		username := parts[1]
		duplicate := false

		clientsMutex.Lock()
		for otherClient := range clients {
			if username == otherClient.username {
				duplicate = true
				break
			}
		}
		if duplicate {
			client.connection.Write([]byte("error: username is in use.\n"))
		} else {
			client.username = username
			client.connection.Write([]byte("username modified.\n"))
		}
		clientsMutex.Unlock()
	}
}

func leaveRoom(client *Client) {
	if client.room == "" {
		return
	}
	roomsMutex.Lock()
	delete(rooms[client.room], client)
	if len(rooms[client.room]) == 0 {
		delete(rooms, client.room)
	}
	roomsMutex.Unlock()
	broadcastSystemMessage(fmt.Sprintf("%s left the room.\n", client.username), client.room)
	client.room = ""
}

func broadcastUserMessage(msg string, sender *Client) {
	if sender.room == "" {
		return
	}

	timestamp := time.Now().Format("15:04")
	var formattedMsg = fmt.Sprintf("[%s@%s]-%s: %s", sender.room, timestamp, sender.username, strings.TrimSpace(msg))

	roomsMutex.Lock()
	roomClients := rooms[sender.room]
	roomsMutex.Unlock()

	clientsMutex.Lock()
	for client := range roomClients {
		if client.connection == sender.connection {
			client.connection.Write([]byte(">> " + formattedMsg + "\n"))
		} else {
			client.connection.Write([]byte("<< " + formattedMsg + "\n"))
		}
	}
	clientsMutex.Unlock()
}

func broadcastSystemMessage(msg string, room string) {
	timestamp := time.Now().Format("15:04")
	formatted := fmt.Sprintf("[system @ %s] %s", timestamp, strings.TrimSpace(msg))

	clientsMutex.Lock()
	for client := range rooms[room] {
		client.connection.Write([]byte(formatted + "\n"))
	}
	clientsMutex.Unlock()
}
