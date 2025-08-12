package main

import (
	"ect_inventory/internal/server"
	"net/http"

	"github.com/gofiber/adaptor/v2"
)

var httpHandler http.Handler

func init() { httpHandler = adaptor.FiberApp(server.New()) }

func Handler(w http.ResponseWriter, r *http.Request) { httpHandler.ServeHTTP(w, r) }
