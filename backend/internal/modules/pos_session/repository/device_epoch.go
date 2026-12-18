package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
)

const deviceEpochKeyPrefix = "pos:device_epoch:"

func (s *Store) deviceEpochKey(deviceID string) string {
	return deviceEpochKeyPrefix + deviceID
}

// CurrentDeviceEpoch returns the revocation epoch for a device. Tokens issued
// with a lower epoch are rejected. Missing keys return 0.
func (s *Store) CurrentDeviceEpoch(ctx context.Context, deviceID string) (uint64, error) {
	if deviceID == "" {
		return 0, nil
	}
	if s.Rdb == nil {
		if s.Db != nil {
			return s.pgCurrentDeviceEpoch(ctx, deviceID)
		}
		return 0, nil
	}
	val, err := s.Rdb.Get(ctx, s.deviceEpochKey(deviceID)).Uint64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("pos: read device epoch: %w", err)
	}
	return val, nil
}

// BumpDeviceEpoch increments the device epoch so all outstanding device JWTs
// for that terminal are invalidated without removing the device binding.
func (s *Store) BumpDeviceEpoch(ctx context.Context, deviceID string) error {
	if deviceID == "" {
		return nil
	}
	if s.Rdb == nil {
		if s.Db != nil {
			return s.pgBumpDeviceEpoch(ctx, deviceID)
		}
		return nil
	}
	if err := s.Rdb.Incr(ctx, s.deviceEpochKey(deviceID)).Err(); err != nil {
		return fmt.Errorf("pos: bump device epoch: %w", err)
	}
	return nil
}
