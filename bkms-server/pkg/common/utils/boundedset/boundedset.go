/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

// Package boundedset 提供并发安全、容量有界的只增集合，用于限制高基数输入（如 Prometheus 标签）的内存与时序膨胀。
package boundedset

import "sync"

// BoundedSet 是一个并发安全、只增不删的容量有界集合。
// 元素一旦加入即永久保留，直到集合内唯一元素数达到 max；此后未见过的元素不再写入，
// 以避免在 Prometheus 等不可安全淘汰标签的场景中出现无界内存或时间序列膨胀。
//
// 零值不可用，请通过 New 创建；当 max <= 0 或接收者为 nil 时，Allow 始终返回 false。
type BoundedSet[T comparable] struct {
	mu   sync.RWMutex
	max  int
	seen map[T]struct{}
}

// New 创建一个最多接纳 max 个唯一元素的 BoundedSet。
func New[T comparable](max int) *BoundedSet[T] {
	if max < 0 {
		max = 0
	}
	return &BoundedSet[T]{
		max:  max,
		seen: make(map[T]struct{}),
	}
}

// Allow 检查并尝试接纳 v：若 v 已在集合中，或集合未满且成功写入 v，返回 true；
// 若集合已满且 v 尚未在集合中，返回 false。
func (s *BoundedSet[T]) Allow(v T) bool {
	if s == nil || s.max <= 0 {
		return false
	}

	s.mu.RLock()
	_, ok := s.seen[v]
	s.mu.RUnlock()
	if ok {
		return true
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.seen[v]; ok {
		return true
	}
	if len(s.seen) >= s.max {
		return false
	}
	s.seen[v] = struct{}{}
	return true
}

// Len 返回当前已接纳的唯一元素数量。
func (s *BoundedSet[T]) Len() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.seen)
}

// Cap 返回集合允许接纳的最大唯一元素数量。
func (s *BoundedSet[T]) Cap() int {
	if s == nil {
		return 0
	}
	return s.max
}
