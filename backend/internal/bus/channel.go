package bus

import (
	"sort"
	"sync"

	"github.com/nexcart/fleet-safety/internal/model"
)

// ChannelBus is an in-process implementation of the event bus using Go channels.
// In production, this would be replaced by a Redis Streams implementation.
type ChannelBus struct {
	ch     chan []model.TelemetryFrame
	done   chan struct{}
	once   sync.Once
}

// NewChannelBus creates a new channel-based event bus with the given buffer size.
func NewChannelBus(bufferSize int) *ChannelBus {
	return &ChannelBus{
		ch:   make(chan []model.TelemetryFrame, bufferSize),
		done: make(chan struct{}),
	}
}

// Publish sends a batch of frames to the channel for async processing.
// Frames are sorted by seq before publishing to ensure ordering.
func (b *ChannelBus) Publish(frames []model.TelemetryFrame) error {
	// Sort by trip_id then seq to ensure consistent processing order.
	sorted := make([]model.TelemetryFrame, len(frames))
	copy(sorted, frames)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].TripID != sorted[j].TripID {
			return sorted[i].TripID < sorted[j].TripID
		}
		return sorted[i].Seq < sorted[j].Seq
	})

	select {
	case b.ch <- sorted:
	case <-b.done:
	}
	return nil
}

// Subscribe starts consuming frame batches from the channel, calling handler for each frame.
// This blocks until Close() is called.
func (b *ChannelBus) Subscribe(handler func(frame model.TelemetryFrame)) error {
	for {
		select {
		case batch := <-b.ch:
			for _, frame := range batch {
				handler(frame)
			}
		case <-b.done:
			return nil
		}
	}
}

// Close shuts down the bus.
func (b *ChannelBus) Close() error {
	b.once.Do(func() {
		close(b.done)
	})
	return nil
}
