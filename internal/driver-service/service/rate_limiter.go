package driver

import (
	"sync"
	"time"
)

// LocationRateLimiter controls the frequency of location updates per driver
type LocationRateLimiter struct {
	lastUpdate map[string]time.Time
	mutex      sync.RWMutex
	interval   time.Duration
}

// NewLocationRateLimiter creates a new rate limiter with 3-second interval
func NewLocationRateLimiter() *LocationRateLimiter {
	return &LocationRateLimiter{
		lastUpdate: make(map[string]time.Time),
		mutex:      sync.RWMutex{},
		interval:   3 * time.Second, // Max 1 update per 3 seconds
	}
}

// CanUpdate checks if driver can update location (rate limit check)
func (r *LocationRateLimiter) CanUpdate(driverID string) bool {
	r.mutex.RLock()
	lastTime, exists := r.lastUpdate[driverID]
	r.mutex.RUnlock()
	
	if !exists {
		return true // First update allowed
	}
	
	return time.Since(lastTime) >= r.interval
}

// UpdateTime records the current time for driver's location update
func (r *LocationRateLimiter) UpdateTime(driverID string) {
	r.mutex.Lock()
	r.lastUpdate[driverID] = time.Now()
	r.mutex.Unlock()
}

// CleanupOldEntries removes entries older than 1 hour to prevent memory leak
func (r *LocationRateLimiter) CleanupOldEntries() {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	
	cutoff := time.Now().Add(-1 * time.Hour)
	for driverID, lastTime := range r.lastUpdate {
		if lastTime.Before(cutoff) {
			delete(r.lastUpdate, driverID)
		}
	}
}

// GetRemainingTime returns how much time left before next update is allowed
func (r *LocationRateLimiter) GetRemainingTime(driverID string) time.Duration {
	r.mutex.RLock()
	lastTime, exists := r.lastUpdate[driverID]
	r.mutex.RUnlock()
	
	if !exists {
		return 0 // Can update immediately
	}
	
	elapsed := time.Since(lastTime)
	if elapsed >= r.interval {
		return 0 // Can update now
	}
	
	return r.interval - elapsed
}
