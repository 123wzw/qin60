package db

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

type RedisManager struct {
	client *redis.Client
	ctx    context.Context
}

func NewRedisManager(addr, password string, db int) *RedisManager {
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	return &RedisManager{
		client: rdb,
		ctx:    context.Background(),
	}
}

func (r *RedisManager) SetPlayerOnline(playerID, serverID string, ttl time.Duration) error {
	return r.client.Set(r.ctx, "player:online:"+playerID, serverID, ttl).Err()
}

func (r *RedisManager) SetPlayerOffline(playerID string) error {
	return r.client.Del(r.ctx, "player:online:"+playerID).Err()
}

func (r *RedisManager) IsPlayerOnline(playerID string) (bool, error) {
	val, err := r.client.Exists(r.ctx, "player:online:"+playerID).Result()
	if err != nil {
		return false, err
	}
	return val > 0, nil
}

func (r *RedisManager) GetOnlineCount() (int64, error) {
	var cursor uint64
	var count int64
	for {
		keys, nextCursor, err := r.client.Scan(r.ctx, cursor, "player:online:*", 100).Result()
		if err != nil {
			return 0, err
		}
		count += int64(len(keys))
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return count, nil
}

func (r *RedisManager) SetRoomState(roomID string, state []byte, ttl time.Duration) error {
	return r.client.Set(r.ctx, "room:state:"+roomID, state, ttl).Err()
}

func (r *RedisManager) GetRoomState(roomID string) ([]byte, error) {
	val, err := r.client.Get(r.ctx, "room:state:"+roomID).Bytes()
	if err != nil {
		return nil, err
	}
	return val, nil
}

func (r *RedisManager) DeleteRoomState(roomID string) error {
	return r.client.Del(r.ctx, "room:state:"+roomID).Err()
}

func (r *RedisManager) AddToMatchQueue(playerID string, mmr int) error {
	pipe := r.client.Pipeline()
	pipe.ZAdd(r.ctx, "match:queue", &redis.Z{
		Score:  float64(mmr),
		Member: playerID,
	})
	pipe.Set(r.ctx, "match:queue:mmr:"+playerID, mmr, 0)
	_, err := pipe.Exec(r.ctx)
	return err
}

func (r *RedisManager) RemoveFromMatchQueue(playerID string) error {
	pipe := r.client.Pipeline()
	pipe.ZRem(r.ctx, "match:queue", playerID)
	pipe.Del(r.ctx, "match:queue:mmr:"+playerID)
	_, err := pipe.Exec(r.ctx)
	return err
}

func (r *RedisManager) GetMatchQueueRange(minMMR, maxMMR int) ([]string, error) {
	result, err := r.client.ZRangeByScore(r.ctx, "match:queue", &redis.ZRangeBy{
		Min: fmt.Sprintf("%d", minMMR),
		Max: fmt.Sprintf("%d", maxMMR),
	}).Result()
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *RedisManager) SetPlayerSession(playerID, sessionData string, ttl time.Duration) error {
	return r.client.Set(r.ctx, "player:session:"+playerID, sessionData, ttl).Err()
}

func (r *RedisManager) GetPlayerSession(playerID string) (string, error) {
	val, err := r.client.Get(r.ctx, "player:session:"+playerID).Result()
	if err != nil {
		return "", err
	}
	return val, nil
}
