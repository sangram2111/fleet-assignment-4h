package bus

import "github.com/nexcart/fleet-safety/internal/model"

// Publisher sends frames to the event bus for async processing.
type Publisher interface {
	Publish(frames []model.TelemetryFrame) error
}

// Consumer interface for reading from the bus.
// In production this would be backed by Redis Streams with XREADGROUP.
type Consumer interface {
	// Subscribe registers a handler that will be called for each frame.
	Subscribe(handler func(frame model.TelemetryFrame)) error
	// Close shuts down the consumer.
	Close() error
}
