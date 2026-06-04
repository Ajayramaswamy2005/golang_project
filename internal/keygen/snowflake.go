package keygen

import (
	"errors"
	"sync"
	"time"
)

const (
	// Epoch set to January 1, 2026 00:00:00 UTC (in milliseconds)
	epoch          int64 = 1767225600000
	nodeBits       uint  = 10
	sequenceBits   uint  = 12
	maxNodeID      int64 = -1 ^ (-1 << nodeBits) // 1023
	maxSequence    int64 = -1 ^ (-1 << sequenceBits) // 4095
	nodeShift      uint  = sequenceBits // 12
	timestampShift uint  = nodeBits + sequenceBits // 22
)

// Snowflake holds state for generating unique sequential IDs in a distributed system.
type Snowflake struct {
	mu        sync.Mutex
	timestamp int64
	nodeID    int64
	sequence  int64
}

// NewSnowflake initializes a new Snowflake generator for a specific node ID.
func NewSnowflake(nodeID int64) (*Snowflake, error) {
	if nodeID < 0 || nodeID > maxNodeID {
		return nil, errors.New("node ID is out of range (0-1023)")
	}
	return &Snowflake{
		nodeID: nodeID,
	}, nil
}

// Generate creates a unique 64-bit integer ID.
func (s *Snowflake) Generate() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixNano() / 1000000 // current millisecond

	// Handle clock synchronization / time drift
	if now < s.timestamp {
		// Wait for the clock to catch up
		diff := s.timestamp - now
		if diff < 10 { // if drift is small, wait it out
			time.Sleep(time.Duration(diff) * time.Millisecond)
			now = time.Now().UnixNano() / 1000000
		} else {
			// If clock drift is too large, fallback to a spin lock or panic/warn.
			// Here we will spin briefly to ensure monotonic behavior
			for now <= s.timestamp {
				now = time.Now().UnixNano() / 1000000
			}
		}
	}

	if now == s.timestamp {
		s.sequence = (s.sequence + 1) & maxSequence
		if s.sequence == 0 {
			// Sequence exhausted in this millisecond, wait for next millisecond
			for now <= s.timestamp {
				now = time.Now().UnixNano() / 1000000
			}
		}
	} else {
		s.sequence = 0
	}

	s.timestamp = now

	// Bitwise composition:
	// - Sign bit (unused, always 0)
	// - 41 bits: Time difference from custom epoch
	// - 10 bits: Node ID (allows 1024 unique instances)
	// - 12 bits: Sequence ID (allows 4096 IDs per millisecond per node)
	id := ((now - epoch) << timestampShift) | (s.nodeID << nodeShift) | s.sequence
	return id
}
