package telemetry

type Envelope struct {
	Vehicle string `json:"vehicle"`
	Device  string `json:"device"`
	ID      string `json:"id"`
	Data    string `json:"data"`
}
