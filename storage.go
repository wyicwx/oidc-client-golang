package oidcclientgolang

import (
	"sync"
	"time"
)

// 存储接口
type Storage interface {
	Get(k string) (any, bool)
	Set(k string, x any, d time.Duration)
	Delete(k string)
}

// 使用 sync.Map 实现的协程安全的 Storage
type SyncMapStorage struct {
	items sync.Map
}

type syncMapStorageItem struct {
	Value    any
	ExpireAt time.Time
}

// Get 从存储中获取键对应的值
func (s *SyncMapStorage) Get(k string) (any, bool) {
	item, ok := s.items.Load(k)
	if !ok {
		return nil, false
	}

	storageItem, ok := item.(syncMapStorageItem)

	if !ok {
		return nil, false
	}

	if time.Now().After(storageItem.ExpireAt) {
		s.items.Delete(k)

		return nil, false
	}

	return storageItem.Value, true
}

// Set 将键值对存入存储，并设置过期时间
// 注意：当前实现没有处理过期时间，如需支持过期功能，需要额外实现
func (s *SyncMapStorage) Set(k string, x any, d time.Duration) {
	item := syncMapStorageItem{
		Value:    x,
		ExpireAt: time.Now().Add(d),
	}

	s.items.Store(k, item)
}

func (s *SyncMapStorage) Delete(k string) {
	s.items.Delete(k)
}

// Prune 清理过期数据
func (s *SyncMapStorage) Prune() {
	s.items.Range(func(k, v any) bool {
		item, ok := v.(syncMapStorageItem)

		if !ok {
			s.items.Delete(k)
		} else {
			if time.Now().After(item.ExpireAt) {
				s.items.Delete(k)
			}
		}

		return true
	})
}

// NewSyncMapStorage 创建一个新的 SyncMapStorage 实例
func NewSyncMapStorage() *SyncMapStorage {
	storage := &SyncMapStorage{}

	// 启动定时器，每分钟执行一次 Prune 方法裁剪过期数据
	ticker := time.NewTicker(1 * time.Minute)
	go func() {
		for range ticker.C {
			storage.Prune()
		}
	}()

	return storage
}
