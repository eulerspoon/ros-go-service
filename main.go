package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"time"
)

type Command struct {
	ROSCommand  string  `json:"ros_command"`
	Speed       float64 `json:"speed"`
	Value       float64 `json:"value"`
	Quantity    int     `json:"quantity"`
	CommandName string  `json:"command_name"`
}

type CalculateRequest struct {
	RouteID     int       `json:"route_id"`
	Commands    []Command `json:"commands"`
	CallbackURL string    `json:"callback_url"`
	Token       string    `json:"token"`
}

type CalculateResponse struct {
	Status  string `json:"status"`
	Result  string `json:"result"`
	RouteID int    `json:"route_id"`
}

const (
	ServerPort       = ":8080"
	AuthToken        = "secret123"
	CalculationDelay = 5 * time.Second
)

func calculateRobotPosition(commands []Command) (x, y, angle float64) {
	x, y, angle = 0.0, 0.0, 0.0

	for _, cmd := range commands {
		for i := 0; i < cmd.Quantity; i++ {
			switch {
			case contains(cmd.ROSCommand, "forward"):
				distance := cmd.Value * cmd.Speed
				x += distance * math.Cos(toRadians(angle))
				y += distance * math.Sin(toRadians(angle))
			case contains(cmd.ROSCommand, "backward"):
				distance := cmd.Value * cmd.Speed
				x -= distance * math.Cos(toRadians(angle))
				y -= distance * math.Sin(toRadians(angle))
			case contains(cmd.ROSCommand, "left"):
				angle += cmd.Value
			case contains(cmd.ROSCommand, "right"):
				angle -= cmd.Value
			}
			angle = math.Mod(angle, 360)
		}
	}

	return x, y, angle
}

func toRadians(degrees float64) float64 {
	return degrees * math.Pi / 180
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func calculateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CalculateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid JSON: %v", err), http.StatusBadRequest)
		return
	}

	if req.Token != AuthToken {
		http.Error(w, "Unauthorized: invalid token", http.StatusUnauthorized)
		return
	}

	log.Printf("Received calculation request for route %d with %d commands",
		req.RouteID, len(req.Commands))

	go func() {
		time.Sleep(CalculationDelay)

		x, y, angle := calculateRobotPosition(req.Commands)

		result := fmt.Sprintf("X=%.2f, Y=%.2f, угол=%.1f°", x, y, angle)

		log.Printf("Calculation completed for route %d: %s", req.RouteID, result)

		sendResultToDjango(req.CallbackURL, req.RouteID, result)
	}()

	response := CalculateResponse{
		Status:  "processing",
		RouteID: req.RouteID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(response)
}

func sendResultToDjango(callbackURL string, routeID int, result string) {
	data := map[string]interface{}{
		"result":   result,
		"route_id": routeID,
		"token":    AuthToken,
	}

	jsonData, _ := json.Marshal(data)

	log.Printf("=== SENDING TO DJANGO ===")
	log.Printf("URL: %s", callbackURL)
	log.Printf("Data: %s", string(jsonData))

	req, err := http.NewRequest("POST", callbackURL, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Printf("Error creating request: %v", err)
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ROS-Go-Service/1.0")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Error sending request: %v", err)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	log.Printf("Django response status: %d", resp.StatusCode)
	log.Printf("Django response body: %s", string(body))
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"service": "ros-calculation-service",
	})
}

func main() {
	http.HandleFunc("/calculate", calculateHandler)
	http.HandleFunc("/health", healthHandler)

	log.Printf("Go calculation service starting on port %s", ServerPort)
	log.Printf("Auth token: %s", AuthToken)
	log.Printf("Calculation delay: %v", CalculationDelay)

	if err := http.ListenAndServe(ServerPort, nil); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
